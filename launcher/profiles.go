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
	Quality string `json:"quality"`
	Console string `json:"console"`
	FPS     int    `json:"fps"`
	Vendor  string `json:"vendor"`
	Reason  string `json:"reason"`
	Jobs    int    `json:"jobs"`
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
	set("HOME", filepath.Join(data, "runtime-local", runtimeID))
	set("CONFIG", filepath.Join(data, "runtime-local", runtimeID, "launcher.toml"))
	set("GAME_DIR", filepath.Dir(s.Game))
	set("DATA_DIR", filepath.Join(data, "saves", runtimeID))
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
		if g.VRAM <= 8500 || p.Quality == "low" {
			set("TEX_PARK_MAX_MB", "3072")
			set("SMALL_CARD_HEADROOM_MB", "512")
		}
	}
	set("CACHE_DIR", filepath.Join(data, "cache", runtimeID, gpuKey, p.Console))
	for _, k := range []string{"BVH_BUILDER", "HW_RT", "RT_HARDWARE", "UPDATE_CHECK", "FRAMEGEN", "FSR_FRAMEGEN", "FIRST_START_PRELOAD", "DLSS"} {
		set(k, "0")
	}
	set("FULLSCREEN", bit(!s.Windowed))
	set("PANEL", bit(s.Overlay))
	set("PIPELINE_BOOK", "1")
	set("FRAME_INTERVAL_MS", fmt.Sprintf("%.3f", 1000/float64(p.FPS)))
	set("LOG", "info")
	if p.Console == "series-x" {
		set("NATIVE_1440P", "1")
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
