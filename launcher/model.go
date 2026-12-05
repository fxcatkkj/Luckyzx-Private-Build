package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const Version = "3.2.5"
const GameExe = "game_scarlett_master.exe"

var gameFiles = []string{GameExe, "shaders.rpf", "common.rpf", "appdata0.rpf", "textures.rpf", "amd_fidelityfx_loader_xbox.dll", "bink2scarlett.dll", "libhttpclient.gdk.dll", "xboxbvhbuilder.dll"}

const runtimeID = "luckyzx"

// Launcher updates can reuse the verified binary when the embedded source is identical.
var runtimeVersions = map[string]string{runtimeID: "3.2.5"}

type Settings struct {
	InstallTools bool   `json:"install_tools"`
	Game         string `json:"game"`
	Runtime      string `json:"runtime"`
	Quality      string `json:"quality"`
	Console      string `json:"console"`
	FPS          int    `json:"fps"`
	Resolution   string `json:"resolution"`
	Texture      string `json:"texture"`
	Display      string `json:"display"`
	WindowSize   string `json:"window_size"`
	Adapter      int    `json:"adapter"`
	FrameGen     bool   `json:"framegen"`
	Overlay      bool   `json:"overlay"`
	Windowed     bool   `json:"windowed"`
	Precompile   bool   `json:"precompile"`
	Repair       bool   `json:"repair"`
	Resume       bool   `json:"resume"`
	Motion       bool   `json:"motion"`
	Cursor       bool   `json:"cursor"`
	Theme        string `json:"theme"`
}

func defaults() Settings {
	return Settings{Runtime: runtimeID, Quality: "auto", Console: "auto", FPS: 30, Adapter: -1, Precompile: true, Repair: true, Resume: true, Motion: true, Cursor: true, Theme: "iris"}
}
func (s Settings) validate() error {
	if _, ok := runtimeVersions[s.Runtime]; !ok {
		return errors.New("Esta versão aceita somente Luckyzx Private Build.")
	}
	if !oneOf(s.Quality, "auto", "low", "medium", "high") || !oneOf(s.Console, "auto", "series-s", "series-x") || !oneOf(s.Theme, "iris", "ember", "mist", "paper") {
		return errors.New("Preferência inválida.")
	}
	if s.FPS != 0 && s.FPS != 30 && s.FPS != 60 && s.FPS != 120 {
		return errors.New("Limite de FPS inválido.")
	}
	if !oneOf(s.Resolution, "", "auto", "1080", "1440", "4k") ||
		!oneOf(s.Texture, "", "auto", "low", "half", "medium", "high", "full") ||
		!oneOf(s.Display, "", "borderless", "windowed", "fullscreen") ||
		!oneOf(s.WindowSize, "", "auto", "1280x720", "1600x900", "1920x1080", "2560x1440") {
		return errors.New("Preferência de vídeo inválida.")
	}
	if s.Console == "series-s" && oneOf(s.Resolution, "1440", "4k") {
		return errors.New("1440p e 4K precisam de Series X com DLSS desligado.")
	}
	if s.Console == "series-x" && s.Resolution == "1080" {
		return errors.New("A saída 1080p está disponível no perfil Series S.")
	}
	if s.Adapter < -1 || s.Adapter > 31 || len(s.Game) > 1000 || strings.ContainsRune(s.Game, 0) {
		return errors.New("Caminho ou adaptador inválido.")
	}
	return nil
}
func oneOf(s string, v ...string) bool {
	for _, x := range v {
		if s == x {
			return true
		}
	}
	return false
}

type Adapter struct {
	Name         string `json:"name"`
	Vendor       uint32 `json:"vendor"`
	VRAM         uint64 `json:"vram_mb"`
	Index        int    `json:"index"`
	Driver       string `json:"driver"`
	DeviceStatus int    `json:"device_status"`
}
type Hardware struct {
	Windows    bool      `json:"windows"`
	OS         string    `json:"os"`
	Build      uint32    `json:"build"`
	Arch       string    `json:"arch"`
	CPU        string    `json:"cpu"`
	Threads    int       `json:"threads"`
	RAM        float64   `json:"ram_gb"`
	Available  float64   `json:"available_gb"`
	Commit     float64   `json:"commit_gb"`
	CommitFree float64   `json:"commit_free_gb"`
	FreeDisk   float64   `json:"free_disk_gb"`
	Adapters   []Adapter `json:"adapters"`
	GPU        *Adapter  `json:"gpu"`
	Errors     []string  `json:"errors"`
	Detected   bool      `json:"detected"`
	AVX        bool      `json:"avx"`
	AVX2       bool      `json:"avx2"`
}

func selectGPU(h *Hardware, s Settings) {
	h.GPU = nil
	for i := range h.Adapters {
		g := &h.Adapters[i]
		if s.Adapter >= 0 {
			if g.Index == s.Adapter {
				h.GPU = g
			}
			continue
		}
		if !supportsVendor(s.Runtime, g.Vendor) {
			continue
		}
		if h.GPU == nil || (h.GPU.DeviceStatus != 0 && g.DeviceStatus == 0) || (g.DeviceStatus == h.GPU.DeviceStatus && g.VRAM > h.GPU.VRAM) {
			h.GPU = g
		}
	}
}

type Check struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}
type Step struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}
type Job struct {
	Kind     string  `json:"kind"`
	Status   string  `json:"status"`
	Runtime  string  `json:"runtime"`
	Stage    string  `json:"stage"`
	Detail   string  `json:"detail"`
	Progress float64 `json:"progress"`
	Done     int64   `json:"done"`
	Total    int64   `json:"total"`
	Started  int64   `json:"started"`
	Elapsed  int64   `json:"elapsed"`
	Steps    []Step  `json:"steps"`
	Error    string  `json:"error"`
}
type LogLine struct {
	ID    int64  `json:"id"`
	Time  string `json:"time"`
	Level string `json:"level"`
	Text  string `json:"text"`
}
type Session struct {
	WorkingBytes     uint64 `json:"working_bytes,omitempty"`
	PrivateBytes     uint64 `json:"private_bytes,omitempty"`
	PeakPrivateBytes uint64 `json:"peak_private_bytes,omitempty"`
	Running          bool   `json:"running"`
	Runtime          string `json:"runtime"`
	Started          int64  `json:"started"`
	Ended            int64  `json:"ended"`
	Exit             string `json:"exit"`
	Message          string `json:"message"`
	Log              string `json:"log"`
}
type Installed struct {
	Version  string `json:"version"`
	Prepared string `json:"prepared"`
	Time     int64  `json:"time"`
	Verified bool   `json:"verified"`
}
type Persistent struct {
	Settings  Settings             `json:"settings"`
	Installed map[string]Installed `json:"installed"`
	Job       Job                  `json:"job"`
	Session   Session              `json:"session"`
	FirstSeen int64                `json:"first_seen"`
}
type App struct {
	mu           sync.Mutex
	data         string
	p            Persistent
	hw           Hardware
	logs         []LogLine
	seq          int64
	token, host  string
	panelTickets map[string]time.Time
	cancel       func()
	shutting     bool
	stop         chan struct{}
	demo         bool
}

func atomicJSON(path string, v any) error {
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		return e
	}
	return atomicWrite(path, b, 0600)
}
func atomicWrite(path string, b []byte, mode os.FileMode) error {
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".lzx-*")
	if e != nil {
		return e
	}
	name := f.Name()
	defer os.Remove(name)
	if _, e = f.Write(b); e != nil {
		f.Close()
		return e
	}
	if e = f.Sync(); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	if e = os.Chmod(name, mode); e != nil {
		return e
	}
	return replaceFile(name, path)
}
func fileSHA(path string) (string, error) {
	f, e := os.Open(path)
	if e != nil {
		return "", e
	}
	defer f.Close()
	h := sha256.New()
	if _, e = io.Copy(h, f); e != nil {
		return "", e
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
func bytesSHA(b []byte) string   { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }
func (a *App) saveLocked() error { return atomicJSON(filepath.Join(a.data, "state.json"), a.p) }
func newApp(data string) (*App, error) {
	for _, d := range []string{"", "logs", "runtimes", "cache", "saves", "backups", "sessions"} {
		if e := os.MkdirAll(filepath.Join(data, d), 0700); e != nil {
			return nil, e
		}
	}
	a := &App{data: data, stop: make(chan struct{})}
	a.p.Settings = defaults()
	a.p.Installed = map[string]Installed{}
	a.p.FirstSeen = time.Now().Unix()
	b, e := os.ReadFile(filepath.Join(data, "state.json"))
	if e == nil {
		if e = json.Unmarshal(b, &a.p); e != nil {
			if er := os.Rename(filepath.Join(data, "state.json"), filepath.Join(data, "backups", fmt.Sprintf("state-%d-invalid.json", time.Now().UnixNano()))); er != nil {
				return nil, er
			}
			a.p = Persistent{Settings: defaults(), Installed: map[string]Installed{}, FirstSeen: time.Now().Unix()}
			a.log("warning", "Configuração inválida guardada em backup; padrões restaurados.")
		}
	} else if !os.IsNotExist(e) {
		return nil, e
	} else {
		a.migrateSettings()
	}
	if a.p.Installed == nil {
		a.p.Installed = map[string]Installed{}
	}
	if a.p.Settings.Runtime != runtimeID {
		a.p.Settings.Runtime = runtimeID
		a.p.Settings.InstallTools = false
		a.p.Settings.Adapter = -1
		a.p.Settings.FrameGen = false
		// Never resume an operation that targeted a different runtime.
		a.p.Job = Job{}
	}
	switch a.p.Settings.Theme {
	case "night":
		a.p.Settings.Theme = "iris"
	case "dusk":
		a.p.Settings.Theme = "ember"
	}
	if e = a.p.Settings.validate(); e != nil {
		if er := atomicJSON(filepath.Join(data, "backups", fmt.Sprintf("state-%d-unsupported.json", time.Now().UnixNano())), a.p); er != nil {
			return nil, er
		}
		game := a.p.Settings.Game
		a.p.Settings = defaults()
		if len(game) <= 1000 && !strings.ContainsRune(game, 0) {
			a.p.Settings.Game = game
		}
		a.log("warning", "Preferências incompatíveis guardadas em backup; padrões restaurados. Seus saves e instalações foram preservados.")
	}
	if a.p.Job.Status == "running" {
		a.p.Job.Status = "interrupted"
		a.p.Job.Detail = "O processo foi interrompido. Os arquivos concluídos serão conferidos antes de continuar."
	}
	if a.p.Session.Running {
		a.p.Session.Running = false
		a.p.Session.Message = "A sessão anterior terminou sem confirmação. Consulte os logs."
	}
	// Integrity is checked from the embedded packages, never trusted from the saved boolean.
	for k, v := range a.p.Installed {
		v.Verified = false
		a.p.Installed[k] = v
	}
	return a, a.saveLocked()
}
func (a *App) migrateSettings() {
	base := filepath.Dir(a.data)
	legacy := []string{
		filepath.Join(base, "LuckyzxLauncherV2", "state.json"),
		filepath.Join(base, "LuckyzxLauncher", "config", "settings.json"),
		filepath.Join(base, "LuckyzxLauncher", "settings.json"),
	}
	for _, path := range legacy {
		b, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var old struct {
			Game     string   `json:"game"`
			Settings Settings `json:"settings"`
		}
		if json.Unmarshal(b, &old) != nil {
			continue
		}
		game := old.Game
		if old.Settings.Game != "" {
			game = old.Settings.Game
		}
		if game == "" || len(game) > 1000 || strings.ContainsRune(game, 0) {
			continue
		}
		a.p.Settings.Game = game
		a.log("info", "Pasta do jogo recuperada da versão anterior.")
		return
	}
}
func (a *App) log(level, msg string) { a.mu.Lock(); defer a.mu.Unlock(); a.logLocked(level, msg) }
func (a *App) logLocked(level, msg string) {
	a.seq++
	if len(msg) > 1600 {
		msg = msg[:1600] + "…"
	}
	l := LogLine{a.seq, time.Now().Format("15:04:05"), level, msg}
	a.logs = append(a.logs, l)
	if len(a.logs) > 350 {
		a.logs = a.logs[len(a.logs)-350:]
	}
	p := filepath.Join(a.data, "logs", "launcher.log")
	if f, e := os.Stat(p); e == nil && f.Size() > 4<<20 {
		os.Remove(p + ".1")
		os.Rename(p, p+".1")
	}
	f, e := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if e == nil {
		fmt.Fprintf(f, "%s [%s] %s\n", time.Now().Format(time.RFC3339), level, msg)
		f.Close()
	}
}
func (a *App) runtimeDir(id string) string {
	return filepath.Join(a.data, "runtimes", id, runtimeVersions[id])
}
func (a *App) busyLocked() bool { return a.p.Job.Status == "running" || a.p.Session.Running }
