//go:build !windows

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
)

func hidden(cmd *exec.Cmd)              {}
func replaceFile(src, dst string) error { return os.Rename(src, dst) }
func openURL(url string) error          { return exec.Command("xdg-open", url).Start() }
func shellOpen(path string) error       { return openURL(path) }
func showError(s string)                { fmt.Fprintln(os.Stderr, s) }
func pickGame(ctx context.Context) (string, error) {
	return "", errors.New("O seletor de jogo está disponível no Windows. Cole o caminho para testar o painel.")
}
func acquireLock(data string) (func(), bool, error) {
	f, e := os.OpenFile(filepath.Join(data, "service.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil, false, e
	}
	e = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if e != nil {
		f.Close()
		if e == syscall.EWOULDBLOCK {
			return func() {}, false, nil
		}
		return nil, false, e
	}
	return func() { syscall.Flock(int(f.Fd()), syscall.LOCK_UN); f.Close() }, true, nil
}
func memory(h *Hardware) {}
func diskFree(path string) float64 {
	var s syscall.Statfs_t
	if syscall.Statfs(path, &s) != nil {
		return 0
	}
	return float64(s.Bavail) * float64(s.Bsize) / (1 << 30)
}
func detectHardware(data string) Hardware {
	return Hardware{Windows: false, OS: runtime.GOOS, Arch: runtime.GOARCH, CPU: "Ambiente de prévia", Threads: runtime.NumCPU(), Errors: []string{"A execução dos runtimes requer Windows x64."}, Adapters: []Adapter{}, Detected: true, FreeDisk: diskFree(data)}
}

func powershellCommand(ctx context.Context, code string) *exec.Cmd {
	return exec.CommandContext(ctx, "false")
}

func killOwnProcessTreeOnCancel(cmd *exec.Cmd) {}

func visualBuildCommand(_ context.Context, _, _, _ string, _ []string) (*exec.Cmd, error) {
	return nil, fmt.Errorf("A compilação da build requer Windows x64.")
}

func watchGameMemory(_ int, _ func(uint64, uint64)) func() { return func() {} }

func applyGameResources(path string) error { return errors.New("Windows necessário para recursos PE") }
