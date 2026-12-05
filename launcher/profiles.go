package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Profile struct {
	Quality    string `json:"quality"`
	Console    string `json:"console"`
	FPS        int    `json:"fps"`
	Resolution string `json:"resolution"`
	Texture    string `json:"texture"`
	Display    string `json:"display"`
	Vendor     string `json:"vendor"`
	Reason     string `json:"reason"`
	Jobs       int    `json:"jobs"`
}

func supportsVendor(_ string, vendor uint32) bool { return vendor == 0x1002 || vendor == 0x10de }

func resolveProfile(s Settings, h Hardware) Profile {
	p := Profile{Quality: s.Quality, Console: s.Console, FPS: s.FPS, Vendor: "Detectando", Jobs: preparationJobs(h)}
	var vram uint64
	if h.GPU != nil {
		vram = h.GPU.VRAM
		switch h.GPU.Vendor {
		case 0x1002:
			p.Vendor = "AMD"
		case 0x10de:
			p.Vendor = "NVIDIA"
		default:
			p.Vendor = "Sem suporte"
		}
	}
	if p.Quality == "auto" {
		p.Quality = "low"
		if vram >= 11500 && h.RAM >= 30 {
			p.Quality = "medium"
		}
		if vram >= 15500 && h.RAM >= 46 {
			p.Quality = "high"
		}
	}
	if p.Console == "auto" {
		p.Console = "series-s"
		if p.Quality != "low" && h.RAM >= 30 && vram >= 11500 {
			p.Console = "series-x"
		}
	}
	if s.Console == "auto" && oneOf(s.Resolution, "1440", "4k") {
		p.Console = "series-x"
	}
	if s.Resolution == "1080" && s.Console == "auto" {
		p.Console = "series-s"
	}
	p.Resolution = s.Resolution
	if !oneOf(p.Resolution, "1080", "1440", "4k") {
		p.Resolution = "1080"
		if p.Console == "series-x" {
			p.Resolution = "1440"
		}
	}
	p.Texture = s.Texture
	if p.Texture == "" || p.Texture == "auto" {
		p.Texture = map[string]string{"low": "half", "medium": "medium", "high": "high"}[p.Quality]
	}
	p.Display = s.Display
	if p.Display == "" {
		p.Display = "borderless"
		if s.Windowed {
			p.Display = "windowed"
		}
	}
	p.Reason = "A seleção usa a GPU e a memória detectadas. RT desligado."
	if h.Detected && (h.RAM < 30 || vram < 11500) {
		p.Reason = "Memória limitada. O perfil automático começa em Series S e restringe tarefas paralelas."
	}
	return p
}

func runtimeEnv(s Settings, h Hardware, root, data, logfile string) ([]string, Profile, error) {
	p := resolveProfile(s, h)
	raw, e := bundled.ReadFile("profiles/luckyzx.json")
	if e != nil {
		return nil, p, e
	}
	vars := map[string]string{}
	if e = json.Unmarshal(raw, &vars); e != nil {
		return nil, p, e
	}
	set := func(k, v string) { vars["DARNER_"+k] = v }
	bit := func(v bool) string {
		if v {
			return "1"
		}
		return "0"
	}
	set("ICON", filepath.Join(root, "lucky.ico"))
	set("HOME", filepath.Join(data, "runtime-local", runtimeID))
	set("CONFIG", filepath.Join(data, "runtime-local", runtimeID, "launcher.toml"))
	set("GAME_DIR", filepath.Dir(s.Game))
	set("DATA_DIR", filepath.Join(data, "saves", runtimeID))
	// Budget for idle DirectStorage buffers across workers. Active requests can finish in full.
	if h.RAM > 0 && h.RAM <= 17 {
		set("DSTORAGE_BUFFER_BUDGET", "64")
	}
	gpuKey := "default"
	if h.GPU != nil {
		g := h.GPU
		gpuKey = fmt.Sprintf("%04x-%d-%s", g.Vendor, g.Index, bytesSHA([]byte(g.Name))[:8])
		set("ADAPTER", g.Name)
		set("ADAPTER_INDEX", strconv.Itoa(g.Index))
		set("ADAPTER_VENDOR", strconv.FormatUint(uint64(g.Vendor), 10))
		if g.Vendor == 0x10de {
			set("HOST_WAVE", "32")
		}
		if g.Vendor == 0x1002 {
			set("MOVIE_FRESH_PLANES", "1")
			set("SKIP_BINK", "0")
			set("LEVELS_ON_DEMAND", "auto")
		}
		if g.Vendor == 0x1002 && h.RAM > 0 && h.RAM <= 17 && g.VRAM > 0 && g.VRAM <= 8500 {
			// Idle upload buffers are kept per pool; in-flight buffers stay alive.
			set("UPLOAD_POOL_MB", "64")
			set("EXACT_POOL_MB", "48")
			workers := 1
			if h.Threads >= 8 && h.Available >= 7 && h.CommitFree >= 12 {
				workers = 2
			}
			set("TRANSLATE_JOBS", strconv.Itoa(workers))
		}
		if g.VRAM <= 8500 || p.Quality == "low" {
			set("TEX_PARK_MAX_MB", "3072")
			set("SMALL_CARD_HEADROOM_MB", "512")
		}
	}
	set("CACHE_DIR", filepath.Join(data, "cache", runtimeID, gpuKey, p.Console))
	for _, k := range []string{"BVH_BUILDER", "HW_RT", "RT_HARDWARE", "UPDATE_CHECK", "FRAMEGEN", "FSR_FRAMEGEN", "FIRST_START_PRELOAD", "DLSS"} {
		set(k, "0")
	}
	switch p.Display {
	case "windowed":
		set("FULLSCREEN", "0")
		if !oneOf(s.WindowSize, "", "auto") {
			set("WINDOW_MAX", s.WindowSize)
		}
	case "fullscreen":
		set("FULLSCREEN", "stretch")
	default:
		set("FULLSCREEN", "1")
	}
	set("TEXTURE_QUALITY", p.Texture)
	set("PANEL", bit(s.Overlay))
	set("PIPELINE_BOOK", "1")
	if p.FPS == 0 {
		// The runtime's native uncapped mode uses its fastest supported clock.
		set("FRAME_INTERVAL_US", "1000")
	} else {
		set("FRAME_INTERVAL_MS", fmt.Sprintf("%.3f", 1000/float64(p.FPS)))
	}
	set("LOG", "info")
	if p.Console == "series-x" && p.Resolution == "1440" {
		set("NATIVE_1440P", "1")
	}
	if p.Console == "series-x" && p.Resolution == "4k" {
		set("NATIVE_4K", "1")
	}
	if logfile != "" {
		set("LOG_FILE", logfile)
	}
	env := []string{}
	for _, kv := range os.Environ() {
		key := strings.ToUpper(strings.SplitN(kv, "=", 2)[0])
		if key == "LOCALAPPDATA" {
			continue
		}
		if strings.HasPrefix(key, "DARNER_") || strings.HasPrefix(key, "LEONIDA_") || strings.HasPrefix(key, "JAXE_") || strings.HasPrefix(key, "VICTORY_") || strings.HasPrefix(key, "MIMALLOC_") {
			continue
		}
		env = append(env, kv)
	}
	env = append(env, "LOCALAPPDATA="+filepath.Join(data, "runtime-local", runtimeID))
	for k, value := range vars {
		env = append(env, k+"="+value)
	}
	return env, p, nil
}
