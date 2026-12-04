package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"
)

var errPaused = errors.New("preparação pausada")
var ansi = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)
var shaderRecords = regexp.MustCompile(`^shader records (\d+)/(\d+) in file (\d+)/(\d+)$`)
var shaderResults = regexp.MustCompile(`^shader results: (\d+) reused, (\d+) translated, (\d+) unsupported$`)
var pipelineCount = regexp.MustCompile(`(\d+) of (\d+),`)

func jobSteps() []Step {
	return []Step{{"hardware", "Seu computador", "pending", ""}, {"game", "Arquivos do jogo", "pending", ""}, {"components", "Runtime e dependências", "pending", ""}, {"settings", "Preferências e saves", "pending", ""}, {"shaders", "Preparar shaders", "pending", ""}, {"warm", "Compilar pipelines", "pending", ""}, {"ready", "Conferência final", "pending", ""}}
}
func (a *App) stage(id, detail string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	j := &a.p.Job
	for i := range j.Steps {
		if j.Steps[i].Status == "running" {
			j.Steps[i].Status = "done"
		}
		if j.Steps[i].ID == id {
			j.Steps[i].Status = "running"
			j.Steps[i].Detail = detail
			j.Progress = 0
		}
	}
	j.Stage = id
	j.Detail = detail
	j.Done = 0
	j.Total = 0
	j.Elapsed = time.Now().Unix() - j.Started
	a.logLocked("info", detail)
	return a.saveLocked()
}
func (a *App) progress(done, total int64, detail string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	j := &a.p.Job
	j.Done = done
	j.Total = total
	j.Detail = detail
	j.Elapsed = time.Now().Unix() - j.Started
	j.Progress = 0
	if total > 0 {
		j.Progress = min(100, float64(done)/float64(total)*100)
	}
}
func (a *App) startJob(kind string) error {
	if !oneOf(kind, "install", "repair", "warm", "play") {
		return errors.New("Ação desconhecida.")
	}
	a.mu.Lock()
	if a.busyLocked() {
		a.mu.Unlock()
		return errors.New("Já existe uma preparação ou sessão em andamento.")
	}
	if a.shutting {
		a.mu.Unlock()
		return errors.New("O serviço está encerrando.")
	}
	s := a.p.Settings
	ctx, cancel := context.WithCancel(context.Background())
	old := a.p.Job
	a.p.Job = Job{Kind: kind, Status: "running", Runtime: s.Runtime, Started: time.Now().Unix(), Steps: jobSteps(), Detail: "Preparando seu espaço…"}
	a.cancel = cancel
	if e := a.saveLocked(); e != nil {
		a.p.Job = old
		a.cancel = nil
		if a.p.Session.Running {
			a.p.Session.Running = false
			a.p.Session.Ended = time.Now().Unix()
		}
		cancel()
		a.mu.Unlock()
		return e
	}
	a.mu.Unlock()
	go func() {
		var er error
		defer func() {
			if p := recover(); p != nil {
				er = fmt.Errorf("falha interna: %v", p)
				a.log("error", string(debug.Stack()))
			}
			if ctx.Err() != nil {
				er = ctx.Err()
			}
			cancel()
			a.finishJob(er)
			debug.FreeOSMemory()
		}()
		er = a.prepare(ctx, kind, s)
	}()
	return nil
}
func (a *App) finishJob(e error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	j := &a.p.Job
	a.cancel = nil
	if a.p.Session.Running {
		a.p.Session.Running = false
		a.p.Session.Ended = time.Now().Unix()
	}
	j.Elapsed = time.Now().Unix() - j.Started
	switch {
	case errors.Is(e, context.Canceled) || errors.Is(e, errPaused):
		j.Status = "paused"
		j.Detail = "Pausado. Os componentes e caches concluídos foram mantidos."
		a.logLocked("warning", j.Detail)
	case e != nil:
		j.Status = "error"
		j.Error = e.Error()
		j.Detail = e.Error()
		a.logLocked("error", e.Error())
		for i := range j.Steps {
			if j.Steps[i].Status == "running" {
				j.Steps[i].Status = "error"
				j.Steps[i].Detail = e.Error()
			}
		}
	default:
		j.Status = "complete"
		j.Progress = 100
		j.Detail = "Tudo preparado. Você pode iniciar uma sessão."
		if j.Kind == "play" {
			j.Detail = "Sessão encerrada. Seus dados foram mantidos."
		}
		for i := range j.Steps {
			j.Steps[i].Status = "done"
		}
		a.logLocked("success", j.Detail)
	}
	if er := a.saveLocked(); er != nil {
		j.Status = "error"
		j.Error = "Não foi possível salvar o progresso: " + er.Error()
		a.logLocked("error", j.Error)
	}
}
func (a *App) prepare(ctx context.Context, kind string, s Settings) error {
	if a.demo {
		return errors.New("A prévia não instala nem executa jogos.")
	}
	if e := a.stage("hardware", "Detectando GPU, driver, CPU, memória e disco…"); e != nil {
		return e
	}
	h := detectHardware(a.data)
	selectGPU(&h, s)
	a.mu.Lock()
	a.hw = h
	ins := copyInstalled(a.p.Installed)
	a.mu.Unlock()
	if e := ctx.Err(); e != nil {
		return e
	}
	// The game path is validated in its own stage; hardware failures stop here.
	for _, c := range checks(s, h, ins) {
		if c.ID != "game" && c.Status == "error" {
			return fmt.Errorf("%s: %s", c.Name, c.Detail)
		}
		if c.Status == "warning" {
			a.log("warning", c.Detail)
		}
	}
	if e := a.stage("game", "Conferindo a pasta e os arquivos essenciais do jogo…"); e != nil {
		return e
	}
	path, e := normalizeGame(s.Game)
	if e != nil {
		return e
	}
	s.Game = path
	if e = validateGame(s.Game); e != nil {
		return e
	}
	a.mu.Lock()
	a.p.Settings.Game = s.Game
	e = a.saveLocked()
	a.mu.Unlock()
	if e != nil {
		return e
	}
	if e = a.stage("components", "Conferindo e preparando os componentes incluídos…"); e != nil {
		return e
	}
	if sourceRuntime(s.Runtime) {
		if e = a.ensureBuilt(ctx, s, h, kind != "play" || s.Repair); e != nil {
			return e
		}
	}
	if e = a.components(ctx, s.Runtime, kind != "play" || s.Repair); e != nil {
		return e
	}
	if e = a.stage("settings", "Aplicando preferências e preservando seus dados…"); e != nil {
		return e
	}
	for _, p := range []string{filepath.Join(a.data, "cache", s.Runtime), filepath.Join(a.data, "saves", s.Runtime), filepath.Join(a.data, "runtime-local", s.Runtime)} {
		if e = os.MkdirAll(p, 0700); e != nil {
			return e
		}
	}
	config := filepath.Join(a.data, "runtime-local", runtimeID, "launcher.toml")
	if e = atomicWrite(config, []byte("# Runtime paths are supplied by Luckyzx.\n"), 0600); e != nil {
		return e
	}
	if e = a.migrateSaves(ctx, s.Runtime); e != nil {
		return e
	}
	env, p, e := runtimeEnv(s, h, a.runtimeDir(s.Runtime), a.data, "")
	if e != nil {
		return e
	}
	if e = a.checkShaderModel(ctx, s, env); e != nil {
		return e
	}
	if e = atomicJSON(filepath.Join(a.data, "sessions", "current-profile.json"), map[string]any{"profile": p, "hardware": h, "settings": s, "runtime_version": runtimeVersions[s.Runtime], "env": victoryVars(env)}); e != nil {
		return e
	}
	fps := "sem limitador do launcher"
	if p.FPS > 0 {
		fps = fmt.Sprintf("limite de %d FPS", p.FPS)
	}
	a.log("info", fmt.Sprintf("%s · %s · %s · %s · RT desligado", p.Vendor, p.Console, p.Resolution, fps))
	if s.FrameGen {
		a.log("warning", "A configuração anterior de geração de quadros foi desativada nesta build.")
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	vars := victoryVars(env)
	// These options affect window decoration and worker budgets, not generated bytecode.
	for _, key := range []string{"ICON", "UPLOAD_POOL_MB", "EXACT_POOL_MB", "TRANSLATE_JOBS"} {
		delete(vars, "DARNER_"+key)
	}
	// Reconstruct the old receipt only where the rendering profile still matches.
	var legacy string
	if s.FPS == 30 || s.FPS == 60 {
		old := victoryVars(env)
		for _, key := range []string{"ICON", "UPLOAD_POOL_MB", "EXACT_POOL_MB", "TRANSLATE_JOBS"} {
			delete(old, "DARNER_"+key)
		}
		delete(old, "DARNER_TEXTURE_QUALITY")
		delete(old, "DARNER_WINDOW_MAX")
		old["DARNER_FULLSCREEN"] = "1"
		if s.Windowed {
			old["DARNER_FULLSCREEN"] = "0"
		}
		if _, native4K := old["DARNER_NATIVE_4K"]; !native4K {
			legacy = preparationStamp(s, h, old)
		}
	}
	for _, key := range []string{"FULLSCREEN", "WINDOW_MAX", "PANEL", "FRAME_INTERVAL_MS", "FRAME_INTERVAL_US", "TEXTURE_QUALITY"} {
		delete(vars, "DARNER_"+key)
	}
	stamp := preparationStamp(s, h, vars)
	a.mu.Lock()
	prepared := a.p.Installed[s.Runtime].Prepared
	a.mu.Unlock()
	if e = a.stage("shaders", "Preparando shaders; os já concluídos são reaproveitados…"); e != nil {
		return e
	}
	if (s.Precompile || kind == "warm") && prepared != stamp && (legacy == "" || prepared != legacy) {
		jobs := preparationJobs(h)
		args := []string{"shaders", filepath.Join(filepath.Dir(s.Game), "shaders.rpf"), s.Game, "--jobs", strconv.Itoa(jobs)}
		if e = a.runPreparationTool(ctx, s, env, "shaders", args, jobs); e != nil {
			return e
		}
		a.mu.Lock()
		v := a.p.Installed[s.Runtime]
		v.Prepared = stamp
		a.p.Installed[s.Runtime] = v
		e = a.saveLocked()
		a.mu.Unlock()
		if e != nil {
			return e
		}
	} else if !s.Precompile && kind != "warm" {
		a.log("warning", "Pré-compilação desativada. O jogo pode compilar shaders durante a sessão.")
	} else {
		a.log("success", "Preparação de shaders já concluída para este jogo, driver e perfil.")
		if prepared != stamp {
			a.mu.Lock()
			v := a.p.Installed[s.Runtime]
			v.Prepared = stamp
			a.p.Installed[s.Runtime] = v
			e = a.saveLocked()
			a.mu.Unlock()
			if e != nil {
				return e
			}
		}
	}
	if e = a.stage("warm", "Compilando pipelines registrados em sessões anteriores…"); e != nil {
		return e
	}
	if kind == "warm" || (s.Precompile && kind != "play") {
		if e = a.runPreparationTool(ctx, s, env, "pipelines", warmArgs(s.Runtime, h), preparationJobs(h)); e != nil {
			return e
		}
		a.log("info", "Na primeira sessão, novas cenas ainda podem compilar pipelines. O cache fica salvo.")
	}
	if e = a.stage("ready", "Conferência final concluída; arquivos do jogo preservados."); e != nil {
		return e
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	if kind == "play" {
		return a.runGame(ctx, s, h, env, p)
	}
	return nil
}

// Advance when the translation output or preparation policy changes.
const shaderPreparationVersion = "3.2.4"

func preparationStamp(s Settings, h Hardware, vars map[string]string) string {
	var gameInfo []string
	for _, n := range []string{GameExe, "shaders.rpf"} {
		f, e := os.Stat(filepath.Join(filepath.Dir(s.Game), n))
		if e == nil {
			gameInfo = append(gameInfo, fmt.Sprintf("%s:%d:%d", n, f.Size(), f.ModTime().UnixNano()))
		}
	}
	b, _ := json.Marshal(map[string]any{"version": shaderPreparationVersion, "game": s.Game, "files": gameInfo, "gpu": h.GPU, "settings": vars})
	return bytesSHA(b)
}
func victoryVars(env []string) map[string]string {
	v := map[string]string{}
	for _, x := range env {
		p := strings.SplitN(x, "=", 2)
		if len(p) == 2 && (strings.HasPrefix(p[0], "VICTORY_") || strings.HasPrefix(p[0], "MIMALLOC_") || strings.HasPrefix(p[0], "JAXE_") || strings.HasPrefix(p[0], "LEONIDA_") || strings.HasPrefix(p[0], "DARNER_")) {
			v[p[0]] = p[1]
		}
	}
	return v
}
func copyInstalled(m map[string]Installed) map[string]Installed {
	n := map[string]Installed{}
	for k, v := range m {
		n[k] = v
	}
	return n
}
func (a *App) migrateSaves(ctx context.Context, id string) error {
	dest := filepath.Join(a.data, "saves", id)
	marker := filepath.Join(dest, ".migration-complete")
	if _, e := os.Stat(marker); e == nil {
		return nil
	}
	// Copy only user-owned legacy saves; never import the saves formerly shipped in a ZIP.
	old := filepath.Join(filepath.Dir(a.data), "LuckyzxLauncher", "saves")
	if _, e := os.Stat(old); os.IsNotExist(e) {
		return atomicWrite(marker, []byte("No legacy saves."), 0600)
	} else if e != nil {
		return e
	}
	if entries, e := os.ReadDir(dest); e != nil {
		return e
	} else if len(entries) > 0 {
		a.log("info", "Saves existentes mantidos; migração automática não mistura pastas de saves.")
		return atomicWrite(marker, []byte("Existing saves preserved."), 0600)
	}
	staging := filepath.Join(a.data, "saves", ".migration-"+id)
	os.RemoveAll(staging)
	if e := os.MkdirAll(staging, 0700); e != nil {
		return e
	}
	e := filepath.WalkDir(old, func(p string, d os.DirEntry, er error) error {
		if er != nil {
			return er
		}
		if er = ctx.Err(); er != nil {
			return er
		}
		if d.Type()&os.ModeSymlink != 0 {
			return errors.New("Um link na pasta antiga exige migração manual.")
		}
		rel, _ := filepath.Rel(old, p)
		to := filepath.Join(staging, rel)
		if d.IsDir() {
			return os.MkdirAll(to, 0700)
		}
		return copyFile(p, to)
	})
	if e != nil {
		return e
	}
	if e = atomicWrite(filepath.Join(staging, ".migration-complete"), []byte("Copied from previous launcher; original untouched."), 0600); e != nil {
		return e
	}
	if e = os.Remove(dest); e != nil {
		return e
	}
	if e = os.Rename(staging, dest); e != nil {
		return e
	}
	a.log("success", "Uma cópia dos saves da versão anterior foi preservada neste runtime.")
	return nil
}

type lockedLog struct {
	mu   sync.Mutex
	f    *os.File
	size int64
}

func (l *lockedLog) write(line string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.size > 64<<20 {
		return
	}
	n, _ := fmt.Fprintln(l.f, line)
	l.size += int64(n)
}

var shaderModelLine = regexp.MustCompile(`(?m)^([0-9]+)\.([0-9]+)\r?$`)

func (a *App) checkShaderModel(ctx context.Context, s Settings, env []string) error {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	dir := a.runtimeDir(s.Runtime)
	cmd := exec.CommandContext(ctx, filepath.Join(dir, runtimeExe(s.Runtime)), "shader-model")
	cmd.Dir, cmd.Env = dir, env
	hidden(cmd)
	output, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	path := filepath.Join(a.data, "logs", "shader-model.log")
	if writeErr := atomicWrite(path, output, 0600); writeErr != nil {
		return writeErr
	}
	match := shaderModelLine.FindSubmatch(output)
	if err != nil || len(match) != 3 {
		return errors.New("Direct3D 12 não respondeu na GPU selecionada. Confira o driver e o arquivo shader-model.log.")
	}
	major, _ := strconv.Atoi(string(match[1]))
	minor, _ := strconv.Atoi(string(match[2]))
	if major < 6 || (major == 6 && minor < 6) {
		return fmt.Errorf("Shader Model %d.%d foi detectado. A build precisa de 6.6 ou superior. Consulte shader-model.log.", major, minor)
	}
	a.log("success", fmt.Sprintf("Direct3D 12 inicializou na GPU selecionada · Shader Model %d.%d.", major, minor))
	return nil
}

// Repeat only a known recovery case, reusing the existing cache.
func (a *App) runPreparationTool(ctx context.Context, s Settings, env []string, name string, args []string, jobs int) error {
	err := a.runTool(ctx, s, env, name, args)
	var failure *processFailure
	if ctx.Err() != nil || !errors.As(err, &failure) || failure.kind != "memory" || jobs < 2 {
		return err
	}
	a.log("warning", "Memória insuficiente na preparação. Retomando uma vez com uma tarefa por vez.")
	retry := append([]string(nil), args...)
	for i, arg := range retry {
		if arg == "--jobs" && i+1 < len(retry) {
			retry[i+1] = "1"
		}
	}
	return a.runTool(ctx, s, env, name+"-retry", retry)
}

type processFailure struct{ kind, message string }

func (e *processFailure) Error() string { return e.message }

func memoryFailure(log string) bool {
	low := strings.ToLower(log)
	return strings.Contains(low, "out of memory") || strings.Contains(low, "failed to allocate") ||
		strings.Contains(low, "paging file is too small") || strings.Contains(low, "os error 1455") ||
		strings.Contains(low, "e_outofmemory") || strings.Contains(low, "lnk1102")
}

func (a *App) runTool(ctx context.Context, s Settings, env []string, kind string, args []string) error {
	path := filepath.Join(a.data, "logs", fmt.Sprintf("%s-%s-%s.log", s.Runtime, kind, time.Now().Format("20060102-150405.000")))
	return a.runProcess(ctx, s, env, path, args, false)
}
func (a *App) runProcess(ctx context.Context, s Settings, env []string, logfile string, args []string, game bool) error {
	f, e := os.OpenFile(logfile, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	log := &lockedLog{f: f}
	log.write(fmt.Sprintf("Luckyzx %s | %s %s | %v", Version, s.Runtime, runtimeVersions[s.Runtime], args))
	cmd := exec.CommandContext(ctx, filepath.Join(a.runtimeDir(s.Runtime), runtimeExe(s.Runtime)), args...)
	cmd.Dir = a.runtimeDir(s.Runtime)
	cmd.Env = env
	hidden(cmd)
	killOwnProcessTreeOnCancel(cmd)
	stdout, e := cmd.StdoutPipe()
	if e != nil {
		return e
	}
	stderr, e := cmd.StderrPipe()
	if e != nil {
		return e
	}
	if e = cmd.Start(); e != nil {
		return fmt.Errorf("Não foi possível iniciar o runtime: %w", e)
	}
	if game {
		stopSampling := watchGameMemory(cmd.Process.Pid, func(working, private uint64) {
			a.mu.Lock()
			defer a.mu.Unlock()
			session := &a.p.Session
			session.WorkingBytes, session.PrivateBytes = working, private
			session.PeakPrivateBytes = max(session.PeakPrivateBytes, private)
		})
		defer stopSampling()
	}
	var wg sync.WaitGroup
	var tailMu sync.Mutex
	var tail [120]failureSignals
	nextLine := 0
	consume := func(r io.Reader) {
		defer wg.Done()
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 8192), 2<<20)
		for sc.Scan() {
			line := ansi.ReplaceAllString(sc.Text(), "")
			log.write(line)
			low := strings.ToLower(line)
			signals := detectFailureSignals(low)
			tailMu.Lock()
			tail[nextLine] = signals
			nextLine = (nextLine + 1) % len(tail)
			tailMu.Unlock()
			if m := shaderRecords.FindStringSubmatch(line); m != nil {
				done, _ := strconv.ParseInt(m[1], 10, 64)
				total, _ := strconv.ParseInt(m[2], 10, 64)
				a.progress(done, total, fmt.Sprintf("Arquivo %s de %s · %d de %d registros de shader analisados.", m[3], m[4], done, total))
			}
			if m := shaderResults.FindStringSubmatch(line); m != nil {
				a.log("info", fmt.Sprintf("Shaders · %s reutilizados · %s traduzidos agora · %s sem tradução.", m[1], m[2], m[3]))
			}
			if m := pipelineCount.FindStringSubmatch(line); m != nil {
				n, _ := strconv.ParseInt(m[1], 10, 64)
				t, _ := strconv.ParseInt(m[2], 10, 64)
				a.progress(n, t, fmt.Sprintf("%d de %d pipelines", n, t))
			}
			if strings.Contains(low, "warm-up deferred") {
				a.log("info", "Pipelines adiados até a primeira sessão gerar o cache.")
			}
			if strings.Contains(low, "error") || strings.Contains(low, "panic") || strings.Contains(low, "exception") || strings.Contains(low, "shaders in the cache") || strings.Contains(low, "pipelines known") {
				a.log("runtime", line)
			}
		}
		if er := sc.Err(); er != nil {
			log.write("Leitura do log: " + er.Error())
			io.Copy(io.Discard, r)
		}
	}
	wg.Add(2)
	go consume(stdout)
	go consume(stderr)
	wg.Wait()
	e = cmd.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if e != nil {
		code := uint32(cmd.ProcessState.ExitCode())
		var signals failureSignals
		for _, line := range tail {
			signals |= line
		}
		msg := classifyFailure(code, signals)
		if game {
			a.mu.Lock()
			a.p.Session.Exit = fmt.Sprintf("0x%08X", code)
			a.p.Session.Message = msg
			a.mu.Unlock()
		}
		kind := "runtime"
		if signals&failureMemory != 0 || code == 0x8007000e {
			kind = "memory"
		}
		return &processFailure{kind, fmt.Sprintf("%s Consulte %s.", msg, filepath.Base(logfile))}
	}
	return nil
}

// Keep only the diagnostic flags for the last 120 lines. Full lines stay on disk.
type failureSignals uint8

const (
	failureMemory failureSignals = 1 << iota
	failureDevice
	failureAdapter
	failurePath
	failureAccess
)

func detectFailureSignals(l string) failureSignals {
	var signals failureSignals
	if memoryFailure(l) {
		signals |= failureMemory
	}
	if strings.Contains(l, "device_removed") || strings.Contains(l, "device_hung") {
		signals |= failureDevice
	}
	if strings.Contains(l, "selected dxgi adapter unavailable") {
		signals |= failureAdapter
	}
	if strings.Contains(l, "os error 3") || strings.Contains(l, "os error 2") {
		signals |= failurePath
	}
	if strings.Contains(l, "os error 5") || strings.Contains(l, "access is denied") {
		signals |= failureAccess
	}
	return signals
}
func classifyFailure(code uint32, signals failureSignals) string {
	switch {
	case signals&failureMemory != 0 || code == 0x8007000e:
		return "O runtime ficou sem memória. Use Series S, qualidade baixa e feche outros programas; confira a paginação do Windows."
	case code == 0x80000003:
		return "O runtime atingiu um breakpoint interno (0x80000003). Os componentes podem estar íntegros e o runtime ainda falhar."
	case signals&failureDevice != 0:
		return "O driver perdeu o dispositivo gráfico. Teste sem geração de quadros e confira o driver."
	case signals&failureAdapter != 0:
		return "A GPU escolhida ficou indisponível. Detecte novamente e confira o adaptador em Preferências."
	case signals&failurePath != 0:
		return "O runtime não encontrou um caminho. Confira a pasta do jogo, o cache e o caminho indicado no log."
	case signals&failureAccess != 0:
		return "O Windows negou acesso a um arquivo. Confira as permissões do caminho indicado no log."
	case code == 0xc0000135:
		return "Uma DLL necessária não pôde ser carregada. Use Reparar e confira o histórico do antivírus."
	case code == 0xc000001d:
		return "O processador encontrou uma instrução incompatível com este runtime."
	default:
		return fmt.Sprintf("O runtime encerrou com erro 0x%08X", code)
	}
}
func (a *App) runGame(ctx context.Context, s Settings, h Hardware, env []string, p Profile) error {
	log := filepath.Join(a.data, "logs", fmt.Sprintf("game-%s-%s.log", s.Runtime, time.Now().Format("20060102-150405.000")))
	a.mu.Lock()
	a.p.Session = Session{Running: true, Runtime: s.Runtime, Started: time.Now().Unix(), Log: filepath.Base(log), Message: "Processo iniciado; aguardando execução do runtime."}
	a.p.Job.Stage = "game"
	a.p.Job.Detail = "Sessão em andamento. Você pode fechar esta aba."
	a.p.Job.Progress = 100
	e := a.saveLocked()
	a.mu.Unlock()
	if e != nil {
		return e
	}
	a.log("info", "Iniciando o jogo com o perfil selecionado.")
	e = a.runProcess(ctx, s, env, log, []string{"run", "--console", p.Console, s.Game, "--execute"}, true)
	a.mu.Lock()
	a.p.Session.Running = false
	a.p.Session.Ended = time.Now().Unix()
	if e == nil {
		a.p.Session.Exit = "0"
		a.p.Session.Message = "Processo encerrado sem código de erro; isso não comprova estabilidade em todas as cenas."
	} else if errors.Is(e, context.Canceled) {
		a.p.Session.Message = "Sessão interrompida pelo usuário."
	}
	a.mu.Unlock()
	return e
}

func preparationJobs(h Hardware) int {
	if h.Available > 0 && h.Available < 7 || h.CommitFree > 0 && h.CommitFree < 12 {
		return 1
	}
	if h.RAM < 24 {
		return 2
	}
	return max(2, min(6, h.Threads/2))
}
func warmArgs(id string, h Hardware) []string {
	args := []string{"warm", "--jobs", strconv.Itoa(preparationJobs(h))}
	if sourceRuntime(id) {
		args = append(args, "--used")
	}
	return args
}
