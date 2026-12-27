// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const workerFile = "data/RabelloAplicar.exe"
const readyFile = "atualizacao.zip"
const statusFile = "resultado.txt"

type pendingUpdate struct{ Version, Hash, Previous string }

func pluginRoot() string {
	base := os.Getenv("ProgramData")
	if !filepath.IsAbs(base) {
		return ""
	}
	return filepath.Join(base, "obs-studio", "plugins", "rabello-multistream")
}
func cacheDir() string {
	dir, err := os.UserCacheDir()
	if err != nil || !filepath.IsAbs(dir) {
		return ""
	}
	return filepath.Join(dir, "RabelloMultistream")
}
func localFile(name string, max int64) ([]byte, error) {
	stat, err := os.Lstat(name)
	if err != nil || !stat.Mode().IsRegular() || stat.Size() < 1 || stat.Size() > max {
		return nil, errInstall
	}
	f, e := os.Open(name)
	if e != nil {
		return nil, errInstall
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, max+1))
	if e != nil || int64(len(b)) != stat.Size() {
		return nil, errInstall
	}
	return b, nil
}

// Write in the same directory, sync and check bytes before any replacement.
func tempFile(target string, b []byte) (string, error) {
	f, e := os.CreateTemp(filepath.Dir(target), ".rabello-*.tmp")
	if e != nil {
		return "", errInstall
	}
	name := f.Name()
	_, e = f.Write(b)
	if e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	saved, readErr := localFile(name, int64(len(b)))
	if e != nil || closeErr != nil || readErr != nil || !bytes.Equal(saved, b) {
		os.Remove(name)
		return "", errInstall
	}
	return name, nil
}
func replaceFile(target string, b []byte) error {
	name, e := tempFile(target, b)
	if e != nil {
		return e
	}
	defer os.Remove(name)
	if os.Rename(name, target) != nil {
		return errInstall
	}
	return nil
}

func validRoot(root string) bool {
	if root == "" {
		return false
	}
	for _, sub := range []string{"", "bin", "bin/64bit", "data", "data/locale"} {
		s, e := os.Lstat(filepath.Join(root, sub))
		if e != nil || !s.IsDir() || s.Mode()&os.ModeSymlink != 0 {
			return false
		}
	}
	return true
}

func prepareWorker(archive []byte, v string) (pendingUpdate, error) {
	root, cache := pluginRoot(), cacheDir()
	exe, e := os.Executable()
	if e != nil || !validRoot(root) || !strings.EqualFold(exe, filepath.Join(root, hostFile)) || cache == "" {
		return pendingUpdate{}, errors.New("A atualização requer a instalação padrão do Rabello em ProgramData.")
	}
	// Run the currently installed helper, never an executable from the incoming ZIP.
	self, e := localFile(exe, 32<<20)
	if e != nil || os.MkdirAll(cache, 0700) != nil || replaceFile(filepath.Join(root, workerFile), self) != nil || replaceFile(filepath.Join(cache, readyFile), archive) != nil {
		return pendingUpdate{}, errInstall
	}
	return pendingUpdate{v, digest(archive), digest(self)}, nil
}

type replacement struct{ target, staged, backup string }

// Prepare all backups first. Commit the host last. A failed rollback leaves
// its recovery copy alongside the original instead of discarding it.
func install(root string, payload map[string][]byte, previous string, idle func() bool, move func(string, string) error) error {
	if !validRoot(root) || !idle() {
		return errInstall
	}
	var plan []replacement
	defer func() {
		for _, r := range plan {
			os.Remove(r.staged)
			if r.backup != "" {
				os.Remove(r.backup)
			}
		}
	}()
	for _, name := range files {
		target := filepath.Join(root, name)
		original, e := localFile(target, 32<<20)
		if e != nil || len(payload[name]) == 0 || name == hostFile && digest(original) != previous {
			return errInstall
		}
		if bytes.Equal(original, payload[name]) {
			continue
		}
		staged, e := tempFile(target, payload[name])
		if e != nil {
			return e
		}
		plan = append(plan, replacement{target, staged, ""})
		backup, e := tempFile(target, original)
		if e != nil {
			return e
		}
		plan[len(plan)-1].backup = backup
	}
	for i, r := range plan {
		if !idle() || move(r.staged, r.target) != nil {
			problem := errInstall
			for j := i - 1; j >= 0; j-- {
				prev := &plan[j]
				if move(prev.backup, prev.target) != nil {
					prev.backup = ""
					problem = errors.New("Restauração incompleta. Reinstale o pacote do GitHub.")
				}
			}
			return problem
		}
	}
	return nil
}

func applyPackage(root, cache string, p pendingUpdate, idle func() bool) error {
	if !newer(p.Version, version) || cache == "" || !validRoot(root) {
		return errArchive
	}
	worker, e := localFile(filepath.Join(root, workerFile), 32<<20)
	if e != nil || digest(worker) != p.Previous {
		return errInstall
	}
	archive, e := localFile(filepath.Join(cache, readyFile), zipLimit)
	if e != nil || digest(archive) != p.Hash {
		return errArchive
	}
	payload, e := unpack(archive, p.Version)
	if e != nil {
		return e
	}
	return install(root, payload, p.Previous, idle, os.Rename)
}

func storeStatus(status string) {
	if dir := cacheDir(); dir != "" {
		replaceFile(filepath.Join(dir, statusFile), []byte(status))
	}
}
func runWorker(args []string) {
	root, cache := pluginRoot(), cacheDir()
	exe, err := os.Executable()
	if err != nil || root == "" || cache == "" || !strings.EqualFold(exe, filepath.Join(root, workerFile)) || len(args) != 4 {
		return
	}
	obsID, err := strconv.ParseUint(args[3], 10, 32)
	if err != nil || obsID == 0 {
		return
	}
	idle := func() bool { return obsClosed(uint32(obsID)) }
	end := time.Now().Add(90 * time.Second)
	for !idle() {
		if time.Now().After(end) {
			storeStatus("aberto")
			return
		}
		time.Sleep(350 * time.Millisecond)
	}
	p := pendingUpdate{args[0], args[1], args[2]}
	if e := applyPackage(root, cache, p, idle); e != nil {
		if e == errInstall {
			storeStatus("permissao")
		} else if e == errArchive {
			storeStatus("pacote")
		} else {
			storeStatus("restauracao")
		}
		return
	}
	os.Remove(filepath.Join(cache, readyFile))
	storeStatus("ok-" + p.Version)
}
