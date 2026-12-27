// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"errors"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

var (
	secure  = syscall.NewLazyDLL("crypt32.dll").NewProc("CryptProtectData")
	reveal  = syscall.NewLazyDLL("crypt32.dll").NewProc("CryptUnprotectData")
	release = syscall.NewLazyDLL("kernel32.dll").NewProc("LocalFree")
	launch  = syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW")
)

type blob struct {
	size uint32
	p    *byte
}

func protect(b []byte, save bool) ([]byte, error) {
	if len(b) == 0 || len(b) > 4<<20 {
		return nil, errors.New("Arquivo de contas inválido.")
	}
	in := blob{uint32(len(b)), &b[0]}
	var out blob
	proc := secure
	if !save {
		proc = reveal
	}
	r, _, _ := proc.Call(uintptr(unsafe.Pointer(&in)), 0, 0, 0, 0, 1, uintptr(unsafe.Pointer(&out)))
	runtime.KeepAlive(b)
	if r == 0 || out.p == nil {
		return nil, errors.New("O Windows não conseguiu abrir ou proteger as contas deste usuário.")
	}
	defer release.Call(uintptr(unsafe.Pointer(out.p)))
	src := unsafe.Slice(out.p, int(out.size))
	dst := append([]byte{}, src...)
	clear(src)
	return dst, nil
}
func openLink(url string) error {
	p, err := syscall.UTF16PtrFromString(url)
	if err != nil {
		return err
	}
	r, _, _ := launch.Call(0, 0, uintptr(unsafe.Pointer(p)), 0, 0, 1)
	if r <= 32 {
		return errors.New("Não foi possível abrir o navegador padrão.")
	}
	return nil
}

func startWorker(p pendingUpdate, obsID int) error {
	root := pluginRoot()
	if root == "" || obsID <= 0 {
		return errInstall
	}
	exe := filepath.Join(root, workerFile)
	b, e := localFile(exe, 32<<20)
	if e != nil || digest(b) != p.Previous {
		return errInstall
	}
	cmd := exec.Command(exe, "--aplicar-atualizacao", p.Version, p.Hash, p.Previous, strconv.Itoa(obsID))
	cmd.Dir = filepath.Dir(exe)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	if e = cmd.Start(); e != nil {
		return errInstall
	}
	return cmd.Process.Release()
}

func obsClosed(obsID uint32) bool {
	h, e := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if e != nil {
		return false
	}
	defer syscall.CloseHandle(h)
	var item syscall.ProcessEntry32
	item.Size = uint32(unsafe.Sizeof(item))
	for e = syscall.Process32First(h, &item); e == nil; e = syscall.Process32Next(h, &item) {
		name := syscall.UTF16ToString(item.ExeFile[:])
		if item.ProcessID == obsID || strings.EqualFold(name, "obs64.exe") || strings.EqualFold(name, "obs32.exe") || strings.EqualFold(name, "RabelloHost.exe") {
			return false
		}
	}
	return e == syscall.ERROR_NO_MORE_FILES
}
