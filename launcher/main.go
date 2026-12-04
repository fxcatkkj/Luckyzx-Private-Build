package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

//go:embed web/*.html web/*.css web/*.js web/*.svg web/media profiles/*.json packages/*.zip packages/catalog.json LICENSE
var bundled embed.FS

type serviceInfo struct {
	URL     string `json:"url"`
	Token   string `json:"token"`
	PID     int    `json:"pid"`
	Version string `json:"version"`
}

func validService(svc serviceInfo) bool {
	u, err := url.Parse(svc.URL)
	if err != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" ||
		u.User != nil || u.Path != "/" || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	if port, err := strconv.ParseUint(u.Port(), 10, 16); err != nil || port == 0 {
		return false
	}
	key, err := hex.DecodeString(svc.Token)
	return err == nil && len(key) == 32 && svc.Version != ""
}

func main() {
	if e := run(); e != nil {
		showError("Não foi possível iniciar o Luckyzx Launcher.\n\n" + e.Error())
		os.Exit(1)
	}
}
func run() error {
	dataFlag := flag.String("data-dir", "", "Pasta de dados (testes/desenvolvimento)")
	noBrowser := flag.Bool("no-browser", false, "Não abre o navegador")
	demo := flag.Bool("demo", false, "Prévia com dados de exemplo; não instala nem inicia jogos")
	flag.Parse()
	data := *dataFlag
	if data == "" {
		base := os.Getenv("LOCALAPPDATA")
		if base == "" {
			var e error
			base, e = os.UserConfigDir()
			if e != nil {
				return e
			}
		}
		data = filepath.Join(base, "LuckyzxLauncherV3")
	}
	var e error
	data, e = filepath.Abs(data)
	if e != nil {
		return e
	}
	if e = os.MkdirAll(data, 0700); e != nil {
		return e
	}
	unlock, first, e := acquireLock(data)
	if e != nil {
		return e
	}
	if !first {
		for i := 0; i < 15; i++ {
			b, er := os.ReadFile(filepath.Join(data, "service.json"))
			if er == nil {
				var svc serviceInfo
				if json.Unmarshal(b, &svc) == nil && validService(svc) {
					req, _ := http.NewRequest("GET", svc.URL+"api/ping", nil)
					req.Header.Set("X-Launcher-Token", svc.Token)
					c := http.Client{Timeout: time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
					resp, er := c.Do(req)
					if er == nil {
						resp.Body.Close()
						if resp.StatusCode == 200 {
							if svc.Version != Version {
								return fmt.Errorf("O Luckyzx %s ainda está ativo. Encerre o serviço pelo painel antigo e abra o Luckyzx %s novamente.", svc.Version, Version)
							}
							if *noBrowser {
								return nil
							}
							return openURL(svc.URL + "#session=" + svc.Token)
						}
					}
				}
			}
			time.Sleep(200 * time.Millisecond)
		}
		return errors.New("Já há um serviço Luckyzx ativo, mas ele não respondeu. Aguarde a preparação terminar; consulte a pasta de logs se o problema persistir.")
	}
	defer unlock()
	a, e := newApp(data)
	if e != nil {
		return e
	}
	a.demo = *demo
	token := make([]byte, 32)
	if _, e = rand.Read(token); e != nil {
		return e
	}
	a.token = hex.EncodeToString(token)
	listener, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return e
	}
	defer listener.Close()
	a.host = listener.Addr().String()
	url := "http://" + a.host + "/"
	if e = atomicJSON(filepath.Join(data, "service.json"), serviceInfo{url, a.token, os.Getpid(), Version}); e != nil {
		return e
	}
	defer os.Remove(filepath.Join(data, "service.json"))
	srv := http.Server{Handler: a.handler(), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 40 * time.Second, MaxHeaderBytes: 8192, ReadTimeout: 15 * time.Second}
	serverErr := make(chan error, 1)
	go func() { serverErr <- srv.Serve(listener) }()
	go a.initialDetect()
	a.log("info", "Luckyzx Web v"+Version+" pronto. Fechar a aba mantém o serviço ativo; use Encerrar no painel para sair.")
	if *noBrowser {
		fmt.Println(url + "#session=" + a.token)
	} else if e = openURL(url + "#session=" + a.token); e != nil {
		showError("O navegador não abriu automaticamente. Cole este endereço no navegador:\n\n" + url + "#session=" + a.token)
	}
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt)
	defer signal.Stop(signals)
	select {
	case <-a.stop:
	case <-signals:
		a.mu.Lock()
		if a.cancel != nil {
			a.cancel()
		}
		a.mu.Unlock()
	case er := <-serverErr:
		if er != http.ErrServerClosed {
			return er
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	srv.Shutdown(ctx)
	return nil
}
func (a *App) initialDetect() {
	h := detectHardware(a.data)
	a.mu.Lock()
	if a.demo {
		h = Hardware{Windows: true, OS: "Windows 10 · build 19045", Build: 19045, Arch: "amd64", CPU: "Intel Xeon E5-2696 v3", Threads: 36, RAM: 15.9, Available: 9.4, Commit: 47.9, CommitFree: 30.2, FreeDisk: 533, Adapters: []Adapter{{Name: "AMD Radeon RX 6600", Vendor: 0x1002, VRAM: 8147, Index: 0, Driver: "32.0.21045.29003"}}, AVX: true, AVX2: true, Detected: true, Errors: []string{}}
	}

	selectGPU(&h, a.p.Settings)
	a.hw = h
	resume := a.p.Settings.Resume && a.p.Job.Status == "interrupted" && oneOf(a.p.Job.Kind, "install", "repair", "warm")
	kind := a.p.Job.Kind
	a.saveLocked()
	a.mu.Unlock()
	a.log("info", "Detecção do computador concluída.")
	if resume && !a.demo {
		a.log("info", "Retomando a preparação interrompida; etapas concluídas serão revalidadas.")
		if e := a.startJob(kind); e != nil {
			a.log("error", e.Error())
		}
	}
}
func (a *App) handler() http.Handler {
	web, _ := fs.Sub(bundled, "web")
	files := http.FileServer(http.FS(web))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; connect-src 'self'; frame-ancestors 'none'; object-src 'none'; base-uri 'none'; form-action 'none'")
		if r.Host != a.host {
			http.Error(w, "Host inválido", 403)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Launcher-Token")), []byte(a.token)) != 1 {
				http.Error(w, "Abra o painel pelo Luckyzx Launcher.exe.", 401)
				return
			}
			if origin := r.Header.Get("Origin"); origin != "" && origin != "http://"+a.host {
				http.Error(w, "Origem inválida", 403)
				return
			}
			if r.Method == "POST" {
				if media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || media != "application/json" {
					http.Error(w, "JSON obrigatório", 415)
					return
				}
			}
			a.api(w, r)
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			http.Error(w, "Método inválido", 405)
			return
		}
		files.ServeHTTP(w, r)
	})
}
func sendJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(v)
}
func apiError(w http.ResponseWriter, e error, code int) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": e.Error()})
}
func body(r *http.Request, v any) error {
	defer r.Body.Close()
	const maxJSON = 32 << 10
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxJSON+1))
	if err != nil {
		return err
	}
	if len(raw) > maxJSON {
		return errors.New("Corpo JSON maior que o limite")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if e := dec.Decode(v); e != nil {
		return e
	}
	var rest any
	if dec.Decode(&rest) != io.EOF {
		return errors.New("Corpo JSON inválido")
	}
	return nil
}
func (a *App) snapshot() map[string]any {
	a.mu.Lock()
	s := a.p.Settings
	h := a.hw
	h.Adapters = append([]Adapter{}, h.Adapters...)
	selectGPU(&h, s)
	ins := copyInstalled(a.p.Installed)
	j := a.p.Job
	j.Steps = append([]Step{}, j.Steps...)
	if j.Status == "running" {
		j.Elapsed = time.Now().Unix() - j.Started
	}
	session := a.p.Session
	logs := append([]LogLine{}, a.logs...)
	a.mu.Unlock()
	memory(&h)
	h.FreeDisk = diskFree(a.data)
	if a.demo {
		h.FreeDisk = 533
	}
	return map[string]any{"version": Version, "settings": s, "hardware": h, "installed": ins, "job": j, "session": session, "profile": resolveProfile(s, h), "checks": checks(s, h, ins), "logs": logs, "demo": a.demo, "runtime_versions": runtimeVersions, "data_dir": a.data}
}
func (a *App) api(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		switch r.URL.Path {
		case "/api/ping":
			sendJSON(w, map[string]string{"version": Version})
		case "/api/state":
			sendJSON(w, a.snapshot())
		case "/api/report":
			a.report(w)
		default:
			http.NotFound(w, r)
		}
		return
	}
	if r.Method != "POST" {
		http.Error(w, "Método inválido", 405)
		return
	}
	switch r.URL.Path {
	case "/api/settings":
		var s Settings
		if e := body(r, &s); e != nil {
			apiError(w, e, 400)
			return
		}
		if e := s.validate(); e != nil {
			apiError(w, e, 400)
			return
		}
		a.mu.Lock()
		if a.busyLocked() {
			a.mu.Unlock()
			apiError(w, errors.New("Aguarde ou pause a tarefa antes de mudar as preferências."), 409)
			return
		}
		old := a.p.Settings
		a.p.Settings = s
		e := a.saveLocked()
		if e != nil {
			a.p.Settings = old
		}
		selectGPU(&a.hw, a.p.Settings)
		a.mu.Unlock()
		if e != nil {
			apiError(w, e, 500)
			return
		}
		sendJSON(w, map[string]bool{"ok": true})
	case "/api/action":
		var req struct {
			Action string `json:"action"`
		}
		if e := body(r, &req); e != nil {
			apiError(w, e, 400)
			return
		}
		var e error
		switch req.Action {
		case "install", "repair", "warm", "play":
			e = a.startJob(req.Action)
		case "pause", "stop":
			a.mu.Lock()
			if a.cancel != nil {
				a.cancel()
			} else {
				e = errors.New("Nenhuma tarefa em andamento.")
			}
			a.mu.Unlock()
		case "detect":
			a.mu.Lock()
			busy := a.busyLocked()
			a.mu.Unlock()
			if busy {
				e = errors.New("Aguarde a tarefa atual.")
			} else {
				go a.initialDetect()
			}
		case "open-logs":
			e = shellOpen(filepath.Join(a.data, "logs"))
		case "open-data":
			e = shellOpen(a.data)
		case "shutdown":
			a.mu.Lock()
			if a.busyLocked() {
				e = errors.New("Pause a preparação ou encerre a sessão antes de fechar o serviço.")
			} else if !a.shutting {
				a.shutting = true
				close(a.stop)
			}
			a.mu.Unlock()
		default:
			e = errors.New("Ação desconhecida.")
		}
		if e != nil {
			apiError(w, e, 409)
			return
		}
		sendJSON(w, map[string]bool{"ok": true})
	case "/api/pick-game":
		if a.demo {
			apiError(w, errors.New("Na prévia, o seletor do Windows está indisponível."), 400)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
		defer cancel()
		game, e := pickGame(ctx)
		if e != nil {
			apiError(w, e, 400)
			return
		}
		sendJSON(w, map[string]string{"game": game})
	case "/api/validate-game":
		var req struct {
			Game string `json:"game"`
		}
		if e := body(r, &req); e != nil {
			apiError(w, e, 400)
			return
		}
		game, e := normalizeGame(req.Game)
		if e == nil {
			e = validateGame(game)
		}
		if e != nil {
			apiError(w, e, 400)
			return
		}
		sendJSON(w, map[string]string{"game": game, "detail": "9 arquivos essenciais encontrados. O conteúdo completo do jogo não é validado."})
	default:
		http.NotFound(w, r)
	}
}
func (a *App) report(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="Luckyzx-diagnostico.zip"`)
	z := zip.NewWriter(w)
	defer z.Close()
	state := a.snapshot()
	delete(state, "logs")
	f, _ := z.Create("diagnostico.json")
	json.NewEncoder(f).Encode(state)
	entries, _ := os.ReadDir(filepath.Join(a.data, "logs"))
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() > entries[j].Name() })
	count := 0
	for _, ent := range entries {
		if ent.IsDir() || count >= 8 {
			continue
		}
		path := filepath.Join(a.data, "logs", ent.Name())
		st, e := os.Lstat(path)
		if e != nil || !st.Mode().IsRegular() {
			continue
		}
		r, e := os.Open(path)
		if e != nil {
			continue
		}
		if st.Size() > 2<<20 {
			r.Seek(st.Size()-(2<<20), io.SeekStart)
		}
		out, e := z.Create("logs/" + ent.Name())
		if e == nil {
			io.CopyN(out, r, 2<<20)
		}
		r.Close()
		count++
	}
	f, _ = z.Create("LEIA-ME.txt")
	io.WriteString(f, "Relatório local do Luckyzx. Inclui hardware, preferências, caminhos locais e trechos finais de logs. Não inclui saves nem arquivos do jogo. Revise antes de compartilhar.")
}
