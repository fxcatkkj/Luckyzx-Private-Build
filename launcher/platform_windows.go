//go:build windows

package main

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

var kernel = syscall.NewLazyDLL("kernel32.dll")

func hidden(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}
func replaceFile(src, dst string) error {
	s, e := syscall.UTF16PtrFromString(src)
	if e != nil {
		return e
	}
	d, e := syscall.UTF16PtrFromString(dst)
	if e != nil {
		return e
	}
	r, _, e := kernel.NewProc("MoveFileExW").Call(uintptr(unsafe.Pointer(s)), uintptr(unsafe.Pointer(d)), 0x1|0x8)
	if r == 0 {
		return e
	}
	return nil
}
func openURL(url string) error { return shellOpen(url) }
func shellOpen(target string) error {
	op, _ := syscall.UTF16PtrFromString("open")
	p, e := syscall.UTF16PtrFromString(target)
	if e != nil {
		return e
	}
	r, _, _ := syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW").Call(0, uintptr(unsafe.Pointer(op)), uintptr(unsafe.Pointer(p)), 0, 0, 1)
	if r <= 32 {
		return fmt.Errorf("o Windows não abriu o destino (código %d)", r)
	}
	return nil
}
func showError(msg string) {
	t, _ := syscall.UTF16PtrFromString("Luckyzx Launcher")
	m, _ := syscall.UTF16PtrFromString(msg)
	syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), 0x10)
}
func acquireLock(data string) (func(), bool, error) {
	n, _ := syscall.UTF16PtrFromString("Local\\LuckyzxWeb-" + bytesSHA([]byte(strings.ToLower(data)))[:24])
	h, _, e := kernel.NewProc("CreateMutexW").Call(0, 0, uintptr(unsafe.Pointer(n)))
	if h == 0 {
		return nil, false, e
	}
	if e == syscall.Errno(183) {
		syscall.CloseHandle(syscall.Handle(h))
		return func() {}, false, nil
	}
	return func() { syscall.CloseHandle(syscall.Handle(h)) }, true, nil
}

// Use the installed developer batch file without changing PowerShell policy.
func visualBuildCommand(ctx context.Context, source, vs, cargo string, env []string) (*exec.Cmd, error) {
	if strings.ContainsAny(vs+cargo, "\"%\r\n") {
		return nil, errors.New("O caminho das ferramentas de compilação contém caracteres incompatíveis com o script da Microsoft.")
	}
	system := os.Getenv("SystemRoot")
	if system == "" {
		system = `C:\Windows`
	}
	executable := filepath.Join(system, "System32", "cmd.exe")
	if _, err := os.Stat(filepath.Join(vs, "Common7", "Tools", "VsDevCmd.bat")); err != nil {
		return nil, fmt.Errorf("VsDevCmd.bat não está disponível no Visual Studio detectado: %w", err)
	}
	cmd := exec.CommandContext(ctx, executable)
	cmd.Dir, cmd.Env = source, env
	hidden(cmd)
	cmd.SysProcAttr.CmdLine = `"` + executable + `" /d /v:off /s /c "call "%LUCKYZX_VS%\Common7\Tools\VsDevCmd.bat" -arch=amd64 -host_arch=amd64 && "%LUCKYZX_CARGO%" +1.98.1 build --locked --release --message-format=json-render-diagnostics -p luckyzx-build --jobs %LUCKYZX_JOBS%"`
	return cmd, nil
}

func powershellCommand(ctx context.Context, code string) *exec.Cmd {
	u := utf16.Encode([]rune("[Console]::OutputEncoding=[Text.UTF8Encoding]::new();" + code))
	b := make([]byte, len(u)*2)
	for i, v := range u {
		binary.LittleEndian.PutUint16(b[i*2:], v)
	}
	system := os.Getenv("SystemRoot")
	if system == "" {
		system = `C:\Windows`
	}
	exe := filepath.Join(system, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	cmd := exec.CommandContext(ctx, exe, "-NoProfile", "-NonInteractive", "-STA", "-EncodedCommand", base64.StdEncoding.EncodeToString(b))
	hidden(cmd)
	return cmd
}
func powershell(ctx context.Context, code string) ([]byte, error) {
	return powershellCommand(ctx, code).Output()
}
func pickGame(ctx context.Context) (string, error) {
	out, e := powershell(ctx, `Add-Type -AssemblyName System.Windows.Forms;$d=New-Object Windows.Forms.OpenFileDialog;$d.Title='Selecione game_scarlett_master.exe';$d.Filter='Executável do jogo|game_scarlett_master.exe';if($d.ShowDialog() -eq 'OK'){[Console]::Write($d.FileName)}`)
	if e != nil {
		return "", fmt.Errorf("não foi possível abrir o seletor: %w", e)
	}
	return strings.TrimSpace(strings.TrimPrefix(string(out), "\ufeff")), nil
}
func memory(h *Hardware) {
	var m struct {
		Length, Load                                                  uint32
		Total, Avail, Commit, CommitAvail, Virtual, VirtualAvail, Ext uint64
	}
	m.Length = uint32(unsafe.Sizeof(m))
	r, _, _ := kernel.NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&m)))
	if r != 0 {
		h.RAM = float64(m.Total) / (1 << 30)
		h.Available = float64(m.Avail) / (1 << 30)
		h.Commit = float64(m.Commit) / (1 << 30)
		h.CommitFree = float64(m.CommitAvail) / (1 << 30)
	}
}

// Hold a read-only process handle so PID recycling cannot mix two sessions.
func watchGameMemory(pid int, report func(uint64, uint64)) func() {
	handle, err := syscall.OpenProcess(0x0400|0x0010, false, uint32(pid))
	if err != nil {
		return func() {}
	}
	memoryInfo := kernel.NewProc("K32GetProcessMemoryInfo")
	stop, finished := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(finished)
		defer syscall.CloseHandle(handle)
		timer := time.NewTicker(5 * time.Second)
		defer timer.Stop()
		for {
			var m struct {
				Size, Faults                                                   uint32
				PeakWorking, Working, PeakPaged, Paged, PeakNonpaged, Nonpaged uintptr
				Pagefile, PeakPagefile, Private                                uintptr
			}
			m.Size = uint32(unsafe.Sizeof(m))
			if ok, _, _ := memoryInfo.Call(uintptr(handle), uintptr(unsafe.Pointer(&m)), uintptr(m.Size)); ok != 0 {
				report(uint64(m.Working), uint64(m.Private))
			}
			select {
			case <-stop:
				return
			case <-timer.C:
			}
		}
	}()
	return func() { close(stop); <-finished }
}

func diskFree(path string) float64 {
	p, e := syscall.UTF16PtrFromString(path)
	if e != nil {
		return 0
	}
	var f, t, free uint64
	r, _, _ := kernel.NewProc("GetDiskFreeSpaceExW").Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&f)), uintptr(unsafe.Pointer(&t)), uintptr(unsafe.Pointer(&free)))
	if r == 0 {
		return 0
	}
	return float64(f) / (1 << 30)
}

type comObject struct{ VTable *[32]uintptr }

func comCall(obj *comObject, slot int, args ...uintptr) uintptr {
	fn := obj.VTable[slot]
	a := append([]uintptr{uintptr(unsafe.Pointer(obj))}, args...)
	r, _, _ := syscall.SyscallN(fn, a...)
	runtime.KeepAlive(obj)
	return r
}
func adapters() ([]Adapter, error) {
	type guid struct {
		A    uint32
		B, C uint16
		D    [8]byte
	}
	iid := guid{0x770aae78, 0xf26f, 0x4dba, [8]byte{0xa8, 0x29, 0x25, 0x3c, 0x83, 0xd1, 0xb3, 0x87}}
	var fac *comObject
	r, _, _ := syscall.NewLazyDLL("dxgi.dll").NewProc("CreateDXGIFactory1").Call(uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&fac)))
	if int32(r) < 0 {
		return nil, errors.New("DXGI não enumerou as placas de vídeo")
	}
	defer comCall(fac, 2)
	type desc struct {
		Description                      [128]uint16
		Vendor, Device, SubSys, Revision uint32
		Dedicated, Sys, Shared           uintptr
		Luid                             [2]uint32
		Flags                            uint32
	}
	result := []Adapter{}
	for i := 0; i < 32; i++ {
		var a *comObject
		if int32(comCall(fac, 12, uintptr(i), uintptr(unsafe.Pointer(&a)))) < 0 {
			break
		}
		var d desc
		if int32(comCall(a, 10, uintptr(unsafe.Pointer(&d)))) >= 0 && d.Flags&2 == 0 {
			result = append(result, Adapter{Name: syscall.UTF16ToString(d.Description[:]), Vendor: d.Vendor, VRAM: uint64(d.Dedicated) >> 20, Index: i, Driver: "Não detectado"})
		}
		comCall(a, 2)
	}
	return result, nil
}
func detectHardware(data string) Hardware {
	h := Hardware{Windows: true, Arch: runtime.GOARCH, Threads: runtime.NumCPU(), CPU: "Não detectado", Errors: []string{}, Adapters: []Adapter{}, Detected: true}
	var v struct {
		Size, Major, Minor, Build, Platform uint32
		CSD                                 [128]uint16
	}
	v.Size = uint32(unsafe.Sizeof(v))
	syscall.NewLazyDLL("ntdll.dll").NewProc("RtlGetVersion").Call(uintptr(unsafe.Pointer(&v)))
	h.Build = v.Build
	h.OS = fmt.Sprintf("Windows %d · build %d", v.Major, v.Build)
	if v.Build >= 22000 {
		h.OS = fmt.Sprintf("Windows 11 · build %d", v.Build)
	}
	memory(&h)
	h.FreeDisk = diskFree(data)
	f := kernel.NewProc("IsProcessorFeaturePresent")
	r, _, _ := f.Call(39)
	h.AVX = r != 0
	r, _, _ = f.Call(40)
	h.AVX2 = r != 0
	var e error
	h.Adapters, e = adapters()
	if e != nil {
		h.Errors = append(h.Errors, e.Error())
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	out, e := powershell(ctx, `$ErrorActionPreference='Stop';$c=@(Get-CimInstance Win32_Processor);$g=@(Get-CimInstance Win32_VideoController|Select-Object Name,DriverVersion,ConfigManagerErrorCode);@{cpu=($c.Name -join ' + ');gpu=$g}|ConvertTo-Json -Depth 4 -Compress`)
	if e == nil {
		var c struct {
			CPU string `json:"cpu"`
			GPU []struct {
				Name, DriverVersion    string
				ConfigManagerErrorCode int
			} `json:"gpu"`
		}
		e = json.Unmarshal([]byte(strings.TrimPrefix(string(out), "\ufeff")), &c)
		if e == nil {
			h.CPU = c.CPU
			for i := range h.Adapters {
				var n int
				for _, g := range c.GPU {
					if strings.EqualFold(strings.TrimSpace(g.Name), strings.TrimSpace(h.Adapters[i].Name)) {
						n++
						h.Adapters[i].Driver = g.DriverVersion
						h.Adapters[i].DeviceStatus = g.ConfigManagerErrorCode
					}
				}
				if n != 1 {
					h.Adapters[i].Driver = "Não detectado"
				}
			}
		}
	}
	if e != nil {
		h.Errors = append(h.Errors, "Consulta de CPU/driver indisponível. DXGI e memória são consultados separadamente.")
	}
	return h
}

func killOwnProcessTreeOnCancel(cmd *exec.Cmd) {
	if cmd.Cancel == nil {
		return
	}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return os.ErrProcessDone
		}
		system := os.Getenv("SystemRoot")
		if system == "" {
			system = `C:\Windows`
		}
		c := exec.Command(filepath.Join(system, "System32", "taskkill.exe"), "/PID", fmt.Sprint(cmd.Process.Pid), "/T", "/F")
		hidden(c)
		if e := c.Run(); e != nil {
			return cmd.Process.Kill()
		}
		return nil
	}
}

// Brand the staged copy of our own unsigned Cargo output, preserving all
// other PE resources. The caller verifies the source and publishes by rename.
func applyGameResources(path string) error {
	filename, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	update, _, err := kernel.NewProc("BeginUpdateResourceW").Call(uintptr(unsafe.Pointer(filename)), 0)
	if update == 0 {
		return err
	}
	end := kernel.NewProc("EndUpdateResourceW")
	committed := false
	defer func() {
		if !committed {
			end.Call(update, 1)
		}
	}()
	transfer := func(kind, id, destKind, destID uintptr) error {
		info, _, e := kernel.NewProc("FindResourceW").Call(0, id, kind)
		if info == 0 {
			return e
		}
		size, _, e := kernel.NewProc("SizeofResource").Call(0, info)
		if size == 0 {
			return e
		}
		data, _, e := kernel.NewProc("LoadResource").Call(0, info)
		if data == 0 {
			return e
		}
		bytes, _, e := kernel.NewProc("LockResource").Call(data)
		if bytes == 0 {
			return e
		}
		ok, _, e := kernel.NewProc("UpdateResourceW").Call(update, destKind, destID, 0x0409, bytes, size)
		if ok == 0 {
			return e
		}
		return nil
	}
	for id := uintptr(1); id <= 7; id++ {
		if err := transfer(3, id, 3, id); err != nil {
			return err
		}
	}
	if err := transfer(14, 1, 14, 1); err != nil {
		return err
	}
	if err := transfer(10, 100, 16, 1); err != nil {
		return err
	}
	committed = true // EndUpdateResource consumes the handle on either outcome.
	ok, _, e := end.Call(update, 0)
	if ok == 0 {
		return e
	}
	return nil
}
