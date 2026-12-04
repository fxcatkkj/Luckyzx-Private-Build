package main

import (
	"archive/zip"
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

type SourceSpec struct{ Commit, Profile string }

var sourceSpecs = map[string]SourceSpec{
	runtimeID: {"", "release"},
}

func sourceRuntime(id string) bool { return id == runtimeID }
func runtimeExe(_ string) string   { return "Luckyzx Build.exe" }

type BuildReceipt struct {
	Commit    string `json:"commit"`
	Version   string `json:"version"`
	SHA       string `json:"sha256"`
	Toolchain string `json:"toolchain"`
}

// Restore the exact Luckyzx workspace packaged with this launcher.
func (a *App) restoreSource(ctx context.Context, id string) (string, error) {
	raw, e := bundled.ReadFile("packages/catalog.json")
	if e != nil {
		return "", e
	}
	catalog := map[string]PackageMeta{}
	if e = json.Unmarshal(raw, &catalog); e != nil {
		return "", e
	}
	meta := catalog[id+"-source"]
	if len(meta.SHA) != 64 {
		return "", errors.New("Hash da fonte Luckyzx ausente.")
	}
	root := filepath.Join(a.data, "sources", id, meta.SHA[:16])
	f, e := bundled.Open("packages/" + id + "-source.zip")
	if e != nil {
		return "", e
	}
	defer f.Close()
	hash := sha256.New()
	if _, e = io.Copy(hash, contextReader{ctx, f}); e != nil {
		return "", e
	}
	if hex.EncodeToString(hash.Sum(nil)) != meta.SHA {
		return "", errors.New("O código-fonte incluído não passou na verificação SHA-256.")
	}
	z, e := zip.NewReader(f.(io.ReaderAt), meta.Bytes)
	if e != nil {
		return "", e
	}
	backup := filepath.Join(a.data, "backups", "source-"+time.Now().Format("20060102-150405.000000000"), id)
	count := 0
	for _, entry := range z.File {
		if entry.FileInfo().IsDir() {
			continue
		}
		name, e := safeName(entry.Name)
		if e != nil {
			return "", e
		}
		if entry.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("Link inesperado no código-fonte.")
		}
		parts := strings.SplitN(name, "/", 2)
		if len(parts) != 2 {
			continue
		}
		fm, ok := meta.Files[name]
		if !ok {
			return "", errors.New("Catálogo de fonte inconsistente.")
		}
		_, e = installOne(ctx, root, backup, sourceFile{id + "-source", entry, fm, parts[1]}, true)
		if e != nil {
			return "", e
		}
		count++
		if count%20 == 0 {
			a.progress(int64(count), int64(len(meta.Files)), "Conferindo código-fonte de "+id)
		}
	}
	return root, nil
}
func (a *App) ensureBuilt(ctx context.Context, s Settings, h Hardware, repair bool) error {
	id := s.Runtime
	spec := sourceSpecs[id]
	catalogBytes, err := bundled.ReadFile("packages/catalog.json")
	if err != nil {
		return err
	}
	catalog := map[string]PackageMeta{}
	if err = json.Unmarshal(catalogBytes, &catalog); err != nil {
		return err
	}
	sourceDigest := catalog[id+"-source"].SHA
	if len(sourceDigest) != 64 {
		return errors.New("Hash da fonte Luckyzx ausente.")
	}
	spec.Commit = sourceDigest
	root := a.runtimeDir(id)
	exe := filepath.Join(root, runtimeExe(id))
	receiptPath := filepath.Join(root, "build-receipt.json")
	for _, target := range []string{exe, receiptPath} {
		if err := noLinks(a.data, target); err != nil {
			return err
		}
	}
	var receipt BuildReceipt
	b, _ := os.ReadFile(receiptPath)
	json.Unmarshal(b, &receipt)
	hash, _ := fileSHA(exe)
	if receipt.Commit == spec.Commit && receipt.Version == runtimeVersions[id] && receipt.SHA != "" && receipt.SHA == hash {
		a.log("success", "Compilação local já concluída e conferida: "+id)
		return nil
	}
	// Upgrade the verified 3.2.1 compiler output without running Cargo again.
	legacy := filepath.Join(root, "darner.exe")
	if receipt.Commit == spec.Commit && receipt.Version == runtimeVersions[id] && receipt.SHA != "" {
		if err := noLinks(a.data, legacy); err != nil {
			return err
		}
		if oldHash, err := fileSHA(legacy); err == nil && oldHash == receipt.SHA {
			return a.installGameBinary(legacy, exe, receiptPath, receipt)
		}
	}
	if !repair {
		return errors.New("O runtime compilado está ausente ou alterado. Use Reparar instalação.")
	}
	if runtime.GOOS != "windows" {
		return errors.New("A compilação destes projetos precisa de Windows x64.")
	}
	if h.FreeDisk < 35 {
		return errors.New("A compilação precisa de pelo menos 35 GB livres para ferramentas, dependências e arquivos temporários.")
	}
	source, e := a.restoreSource(ctx, id)
	if e != nil {
		return e
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	a.log("info", "Verificando Visual C++ Build Tools e Windows SDK…")
	vs, e := findVS(ctx)
	if e != nil {
		return e
	}
	if vs == "" {
		if !s.InstallTools {
			return errors.New("Ferramentas C++ ausentes. Abra Instalação e confirme Preparar instalação.")
		}
		installer := filepath.Join(a.data, "downloads", "vs_buildtools.exe")
		if e = a.download(ctx, "https://aka.ms/vs/17/release/vs_buildtools.exe", installer, ""); e != nil {
			return e
		}
		a.log("info", "O Windows pode pedir autorização para instalar Microsoft Visual C++ Build Tools. Não reiniciaremos o computador.")
		// Signature is verified by Windows before elevation. Installer is Microsoft's own UI.
		code := `$ErrorActionPreference='Stop';$s=Get-AuthenticodeSignature -LiteralPath $env:LUCKYZX_INSTALLER;if($s.Status -ne 'Valid' -or $s.SignerCertificate.Subject -notmatch 'O=Microsoft Corporation'){throw 'Assinatura da Microsoft inválida'};$p=Start-Process -FilePath $env:LUCKYZX_INSTALLER -ArgumentList '--passive --wait --norestart --add Microsoft.VisualStudio.Workload.VCTools --includeRecommended' -Verb RunAs -Wait -PassThru;if($p.ExitCode -eq 3010){Write-Output 'A instalação pede reinicialização. Reinicie o Windows e abra o launcher para retomar.';exit 3010};exit $p.ExitCode`
		cmd := powershellCommand(context.Background(), code)
		cmd.Env = append(os.Environ(), "LUCKYZX_INSTALLER="+installer)
		// Never terminate the system installer halfway; a pause is honored once it returns.
		if e = a.loggedCommand(cmd, "buildtools", false); e != nil {
			return fmt.Errorf("Ferramentas C++ não ficaram prontas: %w. Se houve pedido de reinício, reinicie o Windows e retome.", e)
		}
		if e = ctx.Err(); e != nil {
			return e
		}
		vs, e = findVS(ctx)
		if e != nil {
			return e
		}
		if vs == "" {
			return errors.New("Visual C++ x64 não foi localizado após a instalação. Consulte o instalador da Microsoft e retome.")
		}
	}
	tools := filepath.Join(a.data, "toolchain")
	cargoHome := filepath.Join(tools, "cargo")
	rustHome := filepath.Join(tools, "rustup")
	cargo := filepath.Join(cargoHome, "bin", "cargo.exe")
	rustup := filepath.Join(cargoHome, "bin", "rustup.exe")
	env := cleanBuildEnvironment()
	env = append(env, "CARGO_HOME="+cargoHome, "RUSTUP_HOME="+rustHome, "PATH="+filepath.Join(cargoHome, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"), "CARGO_TERM_COLOR=never", "CARGO_NET_RETRY=3", "CARGO_HTTP_TIMEOUT=120")
	if _, e = os.Stat(rustup); e != nil {
		if !s.InstallTools {
			return errors.New("Rust local ausente. Abra Instalação e escolha Preparar e instalar ferramentas.")
		}
		url := "https://static.rust-lang.org/rustup/dist/x86_64-pc-windows-msvc/rustup-init.exe"
		req, _ := http.NewRequestWithContext(ctx, "GET", url+".sha256", nil)
		resp, e := (&http.Client{Timeout: 30 * time.Second}).Do(req)
		if e != nil {
			return fmt.Errorf("Não foi possível conferir o instalador Rust: %w", e)
		}
		b, e = io.ReadAll(io.LimitReader(resp.Body, 1024))
		resp.Body.Close()
		if e != nil || resp.StatusCode != 200 || len(strings.Fields(string(b))) == 0 {
			return errors.New("Checksum oficial do Rust indisponível; tente novamente quando a conexão voltar.")
		}
		expected := strings.Fields(string(b))[0]
		if len(expected) != 64 {
			return errors.New("Checksum Rust inválido.")
		}
		installer := filepath.Join(a.data, "downloads", "rustup-init.exe")
		if e = a.download(ctx, url, installer, expected); e != nil {
			return e
		}
		a.log("info", "Instalando Rust em uma pasta privada do launcher, sem alterar o PATH do sistema…")
		cmd := exec.CommandContext(ctx, installer, "-y", "--no-modify-path", "--profile", "minimal", "--default-host", "x86_64-pc-windows-msvc", "--default-toolchain", "none")
		cmd.Env = env
		hidden(cmd)
		if e = a.loggedCommand(cmd, "rustup", true); e != nil {
			return e
		}
	}
	a.log("info", "Preparando o toolchain Rust 1.98.1 exigido pelos projetos…")
	cmd := exec.CommandContext(ctx, rustup, "toolchain", "install", "1.98.1", "--profile", "minimal", "--target", "x86_64-pc-windows-msvc")
	cmd.Env = env
	hidden(cmd)
	if e = a.loggedCommand(cmd, "rust-toolchain", true); e != nil {
		return e
	}
	jobs := buildJobs(h)
	a.log("info", fmt.Sprintf("Compilando Luckyzx (%s) com até %d tarefas. O Cargo reaproveita as dependências válidas.", spec.Commit[:12], jobs))
	a.progress(0, 0, fmt.Sprintf("Compilando Luckyzx · até %d tarefas em paralelo. O Cargo ainda não informa um total.", jobs))
	target := filepath.Join(a.data, "build", id, spec.Commit)
	buildEnv := append(env, "CARGO_TARGET_DIR="+target, "LUCKYZX_VS="+vs, "LUCKYZX_JOBS="+strconv.Itoa(jobs), "LUCKYZX_CARGO="+cargo,
		"DARNER_BUILD_NAME=Luckyzx Build "+runtimeVersions[id],
		"CARGO_PROFILE_RELEASE_LTO=thin", "CARGO_PROFILE_RELEASE_CODEGEN_UNITS=8")
	cmd, e = visualBuildCommand(ctx, source, vs, cargo, buildEnv)
	if e != nil {
		return e
	}
	e = a.loggedCommand(cmd, "compile-"+id, true)
	var failure *processFailure
	if ctx.Err() == nil && jobs > 1 && errors.As(e, &failure) && failure.kind == "memory" {
		a.log("warning", "Compilação ficou sem memória. Retomando uma vez com um trabalho do Cargo.")
		a.progress(0, 0, "Repetindo a compilação em modo econômico, com uma tarefa.")
		retry, err := visualBuildCommand(ctx, source, vs, cargo, append(buildEnv, "LUCKYZX_JOBS=1"))
		if err != nil {
			return err
		}
		e = a.loggedCommand(retry, "compile-"+id+"-retry", true)
	}
	if e != nil {
		return fmt.Errorf("Compilação de %s interrompida: %w. O progresso foi preservado para uma nova tentativa.", id, e)
	}
	built := filepath.Join(target, spec.Profile, "luckyzx-build.exe")
	hash, e = fileSHA(built)
	if e != nil {
		return e
	}
	if e = os.MkdirAll(root, 0700); e != nil {
		return e
	}
	if _, e = os.Stat(exe); e == nil {
		backup := filepath.Join(a.data, "backups", fmt.Sprintf("build-%s-%d.exe", id, time.Now().UnixNano()))
		if e = copyFile(exe, backup); e != nil {
			return e
		}
	}
	return a.installGameBinary(built, exe, receiptPath, BuildReceipt{spec.Commit, runtimeVersions[id], hash, "1.98.1"})
}

func (a *App) installGameBinary(built, exe, receiptPath string, receipt BuildReceipt) error {
	root := filepath.Dir(exe)
	temp := filepath.Join(root, ".built-"+strconv.FormatInt(time.Now().UnixNano(), 10)+".exe")
	defer os.Remove(temp)
	if e := copyFile(built, temp); e != nil {
		return e
	}
	if hash, e := fileSHA(temp); e != nil || hash != receipt.SHA {
		return errors.New("O binário de origem mudou durante a cópia.")
	}
	if e := applyGameResources(temp); e != nil {
		return fmt.Errorf("Recursos do Luckyzx Build: %w", e)
	}
	hash, e := fileSHA(temp)
	if e != nil {
		return e
	}
	if e = replaceFile(temp, exe); e != nil {
		return e
	}
	receipt.SHA = hash
	if e = atomicJSON(receiptPath, receipt); e != nil {
		return e
	}
	a.log("success", "Luckyzx Build.exe preparado e registrado por SHA-256.")
	return nil
}

func buildJobs(h Hardware) int {
	if h.Available < 5 || h.CommitFree < 12 {
		return 1
	}
	byMemory := min(int(h.Available/2.75), int(h.CommitFree/8))
	return max(1, min(8, max(1, h.Threads/3), byMemory))
}

func cleanBuildEnvironment() []string {
	env := []string{}
	for _, x := range os.Environ() {
		key := strings.ToUpper(strings.SplitN(x, "=", 2)[0])
		if key == "PATH" || key == "GIT_CONFIG" || key == "GIT_CONFIG_COUNT" || key == "CL" || key == "_CL_" || key == "LINK" || key == "_LINK_" || key == "CC" || key == "CXX" || strings.HasPrefix(key, "CARGO_") || strings.HasPrefix(key, "RUST") || strings.HasPrefix(key, "DARNER_") {
			continue
		}
		env = append(env, x)
	}
	return env
}
func findVS(ctx context.Context) (string, error) {
	root := os.Getenv("ProgramFiles(x86)")
	if root == "" {
		root = `C:\Program Files (x86)`
	}
	where := filepath.Join(root, "Microsoft Visual Studio", "Installer", "vswhere.exe")
	if _, e := os.Stat(where); os.IsNotExist(e) {
		return "", nil
	}
	cmd := exec.CommandContext(ctx, where, "-latest", "-version", "[17.0,18.0)", "-products", "*", "-requires", "Microsoft.VisualStudio.Component.VC.Tools.x86.x64", "-property", "installationPath")
	hidden(cmd)
	b, e := cmd.Output()
	if e != nil {
		return "", e
	}
	return strings.TrimSpace(strings.TrimPrefix(string(b), "\ufeff")), nil
}
func (a *App) loggedCommand(cmd *exec.Cmd, name string, cancelTree bool) error {
	if cancelTree {
		killOwnProcessTreeOnCancel(cmd)
	}
	file, e := os.OpenFile(filepath.Join(a.data, "logs", name+".log"), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	defer file.Close()
	log := &lockedLog{f: file}
	out, e := cmd.StdoutPipe()
	if e != nil {
		return e
	}
	errout, e := cmd.StderrPipe()
	if e != nil {
		return e
	}
	if e = cmd.Start(); e != nil {
		return e
	}
	var wg sync.WaitGroup
	var lock sync.Mutex
	var tail []string
	var compiled, reused int
	oom := false
	consume := func(r io.Reader) {
		defer wg.Done()
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 8192), 1<<20)
		for sc.Scan() {
			line := ansi.ReplaceAllString(sc.Text(), "")
			if strings.HasPrefix(name, "compile-") && strings.HasPrefix(line, "{") {
				var event struct {
					Reason  string `json:"reason"`
					Fresh   bool   `json:"fresh"`
					Message struct {
						Rendered string `json:"rendered"`
					} `json:"message"`
				}
				if json.Unmarshal([]byte(line), &event) == nil {
					switch event.Reason {
					case "compiler-artifact":
						lock.Lock()
						if event.Fresh {
							reused++
						} else {
							compiled++
						}
						a.progress(int64(compiled+reused), 0, fmt.Sprintf("%d alvos compilados · %d reaproveitados pelo Cargo.", compiled, reused))
						lock.Unlock()
						continue
					case "compiler-message":
						line = strings.TrimRight(event.Message.Rendered, "\r\n")
					case "build-finished", "build-script-executed":
						continue
					}
				}
			}
			log.write(line)
			lock.Lock()
			oom = oom || memoryFailure(line)
			if strings.Contains(strings.ToLower(line), "error") || strings.Contains(line, "Erro") {
				tail = append(tail, strings.Clone(line[:min(len(line), 400)]))
				if len(tail) > 4 {
					tail = tail[len(tail)-4:]
				}
			}
			lock.Unlock()
			a.log("runtime", line)
		}
		if sc.Err() != nil {
			io.Copy(io.Discard, r)
		}
	}
	wg.Add(2)
	go consume(out)
	go consume(errout)
	wg.Wait()
	e = cmd.Wait()
	if e != nil {
		kind := "build"
		if oom {
			kind = "memory"
		}
		detail := strings.Join(tail, " · ")
		if detail == "" {
			detail = e.Error()
		}
		return &processFailure{kind, fmt.Sprintf("%s: %s. Consulte %s.log", name, detail, name)}
	}
	return nil
}

// Downloads only tool installers from constant official URLs. Partial transfers survive
// restarts; a complete file is accepted only after its expected hash (Rust) or Windows
// Authenticode verification (Microsoft, immediately before executing) succeeds.
func (a *App) download(ctx context.Context, url, dest, expected string) error {
	if expected != "" {
		if h, e := fileSHA(dest); e == nil && h == expected {
			return nil
		}
	}
	if e := os.MkdirAll(filepath.Dir(dest), 0700); e != nil {
		return e
	}
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		if e := ctx.Err(); e != nil {
			return e
		}
		last = downloadAttempt(ctx, url, dest, expected, func(n, total int64) { a.progress(n, total, "Baixando "+filepath.Base(dest)) })
		if last == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		a.log("warning", fmt.Sprintf("Transferência interrompida (%d/3): %s", attempt+1, last))
		timer := time.NewTimer(time.Duration(attempt+1) * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	return fmt.Errorf("Não foi possível baixar %s. O arquivo parcial foi mantido: %w", filepath.Base(dest), last)
}
func downloadAttempt(ctx context.Context, url, dest, expected string, progress func(int64, int64)) error {
	part := dest + ".part"
	offset := int64(0)
	if f, e := os.Stat(part); e == nil {
		offset = f.Size()
	}
	req, e := http.NewRequestWithContext(ctx, "GET", url, nil)
	if e != nil {
		return e
	}
	req.Header.Set("User-Agent", "Luckyzx-Launcher/"+Version)
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
		if b, e := os.ReadFile(part + ".etag"); e == nil && len(b) > 0 {
			req.Header.Set("If-Range", string(b))
		}
	}
	client := http.Client{Timeout: 20 * time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if r.URL.Scheme != "https" {
			return errors.New("redirecionamento sem HTTPS bloqueado")
		}
		if len(via) > 8 {
			return errors.New("redirecionamentos demais")
		}
		return nil
	}}
	resp, e := client.Do(req)
	if e != nil {
		return e
	}
	defer resp.Body.Close()
	if resp.StatusCode == 416 {
		os.Remove(part)
		os.Remove(part + ".etag")
		return errors.New("retomada reiniciada por diferença no tamanho remoto")
	}
	if resp.StatusCode != 200 && resp.StatusCode != 206 {
		return fmt.Errorf("servidor respondeu %d", resp.StatusCode)
	}
	if resp.StatusCode == 200 {
		offset = 0
	} else {
		var from, to, total int64
		if _, e = fmt.Sscanf(resp.Header.Get("Content-Range"), "bytes %d-%d/%d", &from, &to, &total); e != nil || from != offset || to < from {
			os.Remove(part)
			return errors.New("resposta de retomada inválida")
		}
	}
	total := resp.ContentLength
	if total >= 0 {
		total += offset
	}
	if total > 64<<20 {
		return errors.New("instalador maior que o limite esperado")
	}
	flags := os.O_CREATE | os.O_WRONLY
	if offset > 0 {
		flags |= os.O_APPEND
	} else {
		flags |= os.O_TRUNC
	}
	f, e := os.OpenFile(part, flags, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	if tag := resp.Header.Get("ETag"); tag != "" {
		atomicWrite(part+".etag", []byte(tag), 0600)
	}
	buf := make([]byte, 128<<10)
	n := offset
	last := time.Now()
	for {
		read, er := resp.Body.Read(buf)
		if read > 0 {
			if n+int64(read) > 64<<20 {
				return errors.New("limite do instalador excedido")
			}
			if _, e = f.Write(buf[:read]); e != nil {
				return e
			}
			n += int64(read)
			if time.Since(last) > 200*time.Millisecond {
				progress(n, total)
				last = time.Now()
			}
		}
		if er == io.EOF {
			break
		}
		if er != nil {
			return er
		}
	}
	if total >= 0 && n != total {
		return io.ErrUnexpectedEOF
	}
	if e = f.Sync(); e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	if expected != "" {
		h, e := fileSHA(part)
		if e != nil {
			return e
		}
		if h != expected {
			os.Remove(part)
			return errors.New("checksum do instalador não confere")
		}
	}
	progress(n, n)
	if e = replaceFile(part, dest); e != nil {
		return e
	}
	os.Remove(part + ".etag")
	return nil
}
