package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProfileUsesSelectedGPUAndSeparatesCaches(t *testing.T) {
	s := defaults()
	h := Hardware{RAM: 15.9, Available: 9, CommitFree: 20, Threads: 36, Adapters: []Adapter{
		{Name: "AMD Radeon RX 6600", Vendor: 0x1002, VRAM: 8147, Index: 0},
		{Name: "NVIDIA GeForce RTX", Vendor: 0x10de, VRAM: 12288, Index: 1},
	}}
	t.Setenv("DARNER_HW_RT", "1")
	s.Adapter = 0
	selectGPU(&h, s)
	env, p, err := runtimeEnv(s, h, "runtimes", "data", "")
	if err != nil {
		t.Fatal(err)
	}
	v := victoryVars(env)
	if p.Vendor != "AMD" || p.Console != "series-s" || p.Jobs != 2 ||
		v["DARNER_HW_RT"] != "0" || v["DARNER_ADAPTER_INDEX"] != "0" ||
		v["DARNER_TEX_PARK_MAX_MB"] != "3072" || v["DARNER_UPLOAD_POOL_MB"] != "64" ||
		v["DARNER_DSTORAGE_BUFFER_BUDGET"] != "64" || v["DARNER_EXACT_POOL_MB"] != "48" || v["DARNER_TRANSLATE_JOBS"] != "2" ||
		v["DARNER_MOVIE_FRESH_PLANES"] != "1" || v["DARNER_SKIP_BINK"] != "0" || v["DARNER_LEVELS_ON_DEMAND"] != "auto" {
		t.Fatalf("unexpected AMD profile: %+v", p)
	}
	if p := preparationJobs(Hardware{Threads: 36, RAM: 32, Available: 6}); p != 1 {
		t.Fatalf("low available RAM should use 1 job, got %d", p)
	}
	s.Adapter = -1
	h.RAM = 32
	selectGPU(&h, s)
	nvidia, p, err := runtimeEnv(s, h, "runtimes", "data", "")
	if err != nil {
		t.Fatal(err)
	}
	n := victoryVars(nvidia)
	if p.Vendor != "NVIDIA" || p.Console != "series-x" || n["DARNER_HOST_WAVE"] != "32" ||
		n["DARNER_DSTORAGE_BUFFER_BUDGET"] != "" || n["DARNER_MOVIE_FRESH_PLANES"] != "" || n["DARNER_LEVELS_ON_DEMAND"] != "0" || n["DARNER_UPLOAD_POOL_MB"] != "" || n["DARNER_EXACT_POOL_MB"] != "" || n["DARNER_TRANSLATE_JOBS"] != "" ||
		n["DARNER_CACHE_DIR"] == v["DARNER_CACHE_DIR"] || n["DARNER_DATA_DIR"] != v["DARNER_DATA_DIR"] {
		t.Fatalf("unexpected NVIDIA profile: %+v", p)
	}
}

func TestLegacyPreferencesMigrateWithoutResumingOtherBuild(t *testing.T) {
	data := t.TempDir()
	old := defaults()
	old.Theme, old.Runtime, old.Game = "dusk", "revictory", "keep-game"
	save := filepath.Join(data, "state.json")
	if e := atomicJSON(save, Persistent{Settings: old, Job: Job{Kind: "install", Status: "running"}}); e != nil {
		t.Fatal(e)
	}
	a, e := newApp(data)
	if e != nil {
		t.Fatal(e)
	}
	if a.p.Settings.Runtime != runtimeID || a.p.Settings.Game != old.Game ||
		a.p.Settings.Theme != "ember" || a.p.Job.Kind != "" {
		t.Fatalf("bad migration: %+v", a.p)
	}
}

func TestVideoOptionsAndCompileBudget(t *testing.T) {
	s := defaults()
	s.Resolution, s.Display, s.Texture, s.FPS = "4k", "windowed", "half", 0
	s.WindowSize = "1280x720"
	h := Hardware{RAM: 15.9, Available: 5.9, CommitFree: 17, Threads: 36}
	env, p, err := runtimeEnv(s, h, "runtimes", "data", "")
	if err != nil {
		t.Fatal(err)
	}
	vars := victoryVars(env)
	if p.Console != "series-x" || vars["DARNER_NATIVE_4K"] != "1" ||
		vars["DARNER_WINDOW_MAX"] != "1280x720" || vars["DARNER_FULLSCREEN"] != "0" ||
		vars["DARNER_TEXTURE_QUALITY"] != "half" || vars["DARNER_FRAME_INTERVAL_US"] != "1000" {
		t.Fatalf("video options did not reach the runtime: %+v", p)
	}
	s.Console = "series-s"
	if s.validate() == nil {
		t.Fatal("accepted 4K on Series S")
	}
	if got := buildJobs(h); got != 2 {
		t.Fatalf("expected two tasks within the memory budget, got %d", got)
	}
	h.CommitFree = 9
	if got := buildJobs(h); got != 1 {
		t.Fatalf("expected one task with low commit headroom, got %d", got)
	}
}

func TestLauncherReusesMatchingVerifiedRuntime(t *testing.T) {
	a, err := newApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := a.runtimeDir(runtimeID)
	if err = os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	exe := []byte("test fixture; never executed")
	if err = os.WriteFile(filepath.Join(dir, runtimeExe(runtimeID)), exe, 0600); err != nil {
		t.Fatal(err)
	}
	raw, err := bundled.ReadFile("packages/catalog.json")
	var catalog map[string]PackageMeta
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &catalog); err != nil {
		t.Fatal(err)
	}
	receipt := BuildReceipt{
		Commit:  catalog["luckyzx-source"].SHA,
		Version: runtimeVersions[runtimeID], SHA: bytesSHA(exe), Toolchain: "1.98.1",
	}
	if err = atomicJSON(filepath.Join(dir, "build-receipt.json"), receipt); err != nil {
		t.Fatal(err)
	}
	if err = a.ensureBuilt(context.Background(), defaults(), Hardware{}, false); err != nil {
		t.Fatalf("launcher update forced a runtime rebuild: %v", err)
	}
}

func TestIntegrityRepairAndSourceRestore(t *testing.T) {
	ctx := context.Background()
	a, e := newApp(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	root, e := a.restoreSource(ctx, runtimeID)
	if e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(filepath.Join(root, "apps", "luckyzx-build", "src", "warm.rs"))
	if e != nil || !strings.Contains(string(b), "known::try_keys") {
		t.Fatalf("wrong embedded source: %v", e)
	}
	if e = a.components(ctx, runtimeID, true); e != nil {
		t.Fatal(e)
	}
	core := filepath.Join(a.runtimeDir(runtimeID), "D3D12", "D3D12Core.dll")
	digest, e := fileSHA(core)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(core, []byte("damaged"), 0600); e != nil {
		t.Fatal(e)
	}
	if e = a.components(ctx, runtimeID, false); e == nil {
		t.Fatal("accepted damaged SDK")
	}
	if e = a.components(ctx, runtimeID, true); e != nil {
		t.Fatal(e)
	}
	if got, e := fileSHA(core); e != nil || got != digest {
		t.Fatalf("repair did not restore the pinned SDK: %v", e)
	}
}

func TestLocalAPIRejectsUntrustedRequests(t *testing.T) {
	a, err := newApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a.host, a.token = "127.0.0.1:46790", "unit-test-token"
	for _, c := range []struct {
		host, origin, token, media, body string
		code                             int
	}{
		{"foreign.test", "", a.token, "application/json", "{}", 403},
		{a.host, "http://foreign.test", a.token, "application/json", "{}", 403},
		{a.host, "", "", "application/json", "{}", 401},
		{a.host, "", a.token, "application/jsonx", "{}", 415},
		{a.host, "", a.token, "application/json", fmt.Sprintf("{}%33000s", " "), 400},
	} {
		r := httptest.NewRequest(http.MethodPost, "http://"+c.host+"/api/action", strings.NewReader(c.body))
		r.Header.Set("Origin", c.origin)
		r.Header.Set("Content-Type", c.media)
		r.Header.Set("X-Launcher-Token", c.token)
		w := httptest.NewRecorder()
		a.handler().ServeHTTP(w, r)
		if w.Code != c.code {
			t.Fatalf("got %d, want %d: %s", w.Code, c.code, w.Body)
		}
	}
	for _, name := range []string{"../file", "a/../file", "drive:stream", "folder/CON.txt", "folder/COM¹.ini"} {
		if _, e := safeName(name); e == nil {
			t.Errorf("unsafe archive entry accepted: %s", name)
		}
	}
}
