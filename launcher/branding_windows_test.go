package main

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"unsafe"
)

func TestBrandedRuntimeMetadata(t *testing.T) {
	source, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), runtimeExe(runtimeID))
	if err = copyFile(source, target); err != nil {
		t.Fatal(err)
	}
	if err = applyGameResources(target); err != nil {
		t.Fatal(err)
	}

	// Read the public version resource exactly as the Explorer properties page does.
	dll := syscall.NewLazyDLL("version.dll")
	filename, err := syscall.UTF16PtrFromString(target)
	if err != nil {
		t.Fatal(err)
	}
	size, _, err := dll.NewProc("GetFileVersionInfoSizeW").Call(uintptr(unsafe.Pointer(filename)), 0)
	if size == 0 {
		t.Fatal(err)
	}
	info := make([]byte, size)
	ok, _, err := dll.NewProc("GetFileVersionInfoW").Call(uintptr(unsafe.Pointer(filename)), 0, size, uintptr(unsafe.Pointer(&info[0])))
	if ok == 0 {
		t.Fatal(err)
	}
	for key, expected := range map[string]string{"FileDescription": "Luckyzx Build", "OriginalFilename": "Luckyzx Build.exe"} {
		query, _ := syscall.UTF16PtrFromString(`\StringFileInfo\040904b0\` + key)
		var result *uint16
		var length uint32
		ok, _, err = dll.NewProc("VerQueryValueW").Call(uintptr(unsafe.Pointer(&info[0])), uintptr(unsafe.Pointer(query)), uintptr(unsafe.Pointer(&result)), uintptr(unsafe.Pointer(&length)))
		if ok == 0 || length == 0 || result == nil {
			t.Fatalf("%s: %v", key, err)
		}
		if got := syscall.UTF16ToString(unsafe.Slice(result, length)); got != expected {
			t.Fatalf("%s = %q, want %q", key, got, expected)
		}
	}
}
