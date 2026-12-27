// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha1" // Git object identifier, not used as a signature.
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
)

//go:embed version.txt
var versionText string
var version = strings.TrimSpace(versionText)

const githubRoot = "https://api.github.com/repos/itsRabellox/rabello-multistream/git/"
const tokenPage = "https://github.com/settings/personal-access-tokens/new?name=Rabello+Multistream&target_name=itsRabellox&contents=read"
const zipLimit = 32 << 20
const hostFile = "bin/64bit/RabelloHost.exe"
const dllFile = "bin/64bit/rabello-multistream.dll"
const pluginFolder = "plugin/rabello-multistream/"
const zipFolder = "RabelloMultistream/"

var files = []string{"data/locale/pt-BR.ini", "data/locale/en-US.ini", dllFile, hostFile}
var tagRE = regexp.MustCompile("^(0|[1-9][0-9]{0,7})[.](0|[1-9][0-9]{0,7})[.](0|[1-9][0-9]{0,7})$")
var gitRE = regexp.MustCompile("^[a-f0-9]{40}$")
var errNetwork = errors.New("GitHub indisponível. Vou tentar novamente em 5 minutos.")
var errArchive = errors.New("Pacote inválido ou incompleto. A instalação foi mantida.")
var errAccess = errors.New("Confira a validade do token, o repositório selecionado e a permissão Contents de leitura.")
var errInstall = errors.New("Confira a permissão de escrita na pasta do plugin e o espaço livre.")

func newer(a, b string) bool {
	if !tagRE.MatchString(a) || !tagRE.MatchString(b) {
		return false
	}
	aa, bb := strings.Split(a, "."), strings.Split(b, ".")
	for i := range aa {
		x, _ := strconv.Atoi(aa[i])
		y, _ := strconv.Atoi(bb[i])
		if x != y {
			return x > y
		}
	}
	return false
}

type gitEntry struct {
	Path, Type, Mode, SHA string
	Size                  int64
}

func githubData(ctx context.Context, client *http.Client, token, endpoint string, raw bool, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, githubRoot+endpoint, nil)
	if err != nil {
		return nil, errNetwork
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", "Rabello-Multistream/"+version)
	req.Header.Set("Accept", "application/vnd.github+json")
	if raw {
		req.Header.Set("Accept", "application/vnd.github.raw+json")
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, errNetwork
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case 200:
	case 401, 403, 404:
		return nil, errAccess
	default:
		return nil, errNetwork
	}
	if resp.ContentLength > limit {
		return nil, errArchive
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, errNetwork
	}
	if int64(len(b)) > limit {
		return nil, errArchive
	}
	return b, nil
}

func updateClient() *http.Client {
	return &http.Client{Timeout: 90 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// Follow only the root of main. Pin the second request to the exact Git object
// we saw. Neither the index nor an archive can choose a download URL.
func latest(ctx context.Context, client *http.Client, token, base string) (string, gitEntry, error) {
	index, err := githubData(ctx, client, token, "trees/main", false, 2<<20)
	if err != nil {
		return "", gitEntry{}, err
	}
	var tree struct {
		Truncated bool
		Tree      []gitEntry
	}
	if json.Unmarshal(index, &tree) != nil || tree.Truncated || tree.Tree == nil {
		return "", gitEntry{}, errNetwork
	}
	best := base
	var file gitEntry
	for _, entry := range tree.Tree {
		if entry.Type != "blob" || entry.Mode != "100644" {
			continue
		}
		v, ok := strings.CutPrefix(entry.Path, "Rabello-Multistream-")
		if !ok {
			continue
		}
		v, ok = strings.CutSuffix(v, "-Windows-x64.zip")
		if ok && newer(v, best) {
			best = v
			file = entry
		}
	}
	return best, file, nil
}

func download(ctx context.Context, client *http.Client, token string, info gitEntry) ([]byte, error) {
	if !gitRE.MatchString(info.SHA) || info.Size < 1 || info.Size > zipLimit {
		return nil, errArchive
	}
	b, err := githubData(ctx, client, token, "blobs/"+info.SHA, true, info.Size)
	if err != nil {
		return nil, err
	}
	h := sha1.New()
	fmt.Fprintf(h, "blob %d\x00", len(b))
	h.Write(b)
	if int64(len(b)) != info.Size || fmt.Sprintf("%x", h.Sum(nil)) != info.SHA {
		return nil, errArchive
	}
	return b, nil
}

func digest(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

func checkedFile(f *zip.File, max int64) ([]byte, error) {
	if f.UncompressedSize64 == 0 || f.UncompressedSize64 > uint64(max) {
		return nil, errArchive
	}
	r, e := f.Open()
	if e != nil {
		return nil, errArchive
	}
	defer r.Close()
	b, e := io.ReadAll(io.LimitReader(r, max+1))
	if e != nil || len(b) > int(max) || uint64(len(b)) != f.UncompressedSize64 {
		return nil, errArchive
	}
	return b, nil
}

// Only return the four installed files. Never extract or execute bundled
// installers, build scripts or arbitrary archive paths.
func unpack(b []byte, v string) (map[string][]byte, error) {
	if !tagRE.MatchString(v) || len(b) > zipLimit {
		return nil, errArchive
	}
	z, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if e != nil || len(z.File) > 512 {
		return nil, errArchive
	}
	byName := map[string]*zip.File{}
	for _, f := range z.File {
		name, ok := strings.CutPrefix(f.Name, zipFolder)
		if !ok || name == "" || !f.Mode().IsRegular() || path.Clean(name) != name || strings.HasPrefix(name, "/") || strings.HasPrefix(name, "..") || strings.ContainsAny(name, "\\:\r\n\x00") || byName[name] != nil {
			return nil, errArchive
		}
		byName[name] = f
	}
	if byName["SHA256.txt"] == nil {
		return nil, errArchive
	}
	sums, e := checkedFile(byName["SHA256.txt"], 128<<10)
	if e != nil {
		return nil, e
	}
	hashes := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(sums)), "\n") {
		sum, name, ok := strings.Cut(strings.TrimSuffix(line, "\r"), "  ")
		if !ok || len(sum) != 64 || hashes[name] != "" {
			return nil, errArchive
		}
		hashes[name] = sum
	}
	read := func(name string, limit int64) ([]byte, error) {
		if byName[name] == nil {
			return nil, errArchive
		}
		data, e := checkedFile(byName[name], limit)
		if e != nil || digest(data) != hashes[name] {
			return nil, errArchive
		}
		return data, nil
	}
	marker, e := read("src/version.txt", 64)
	if e != nil || strings.TrimSpace(string(marker)) != v {
		return nil, errArchive
	}
	out := map[string][]byte{}
	for _, name := range files {
		var limit int64 = 64 << 10
		switch name {
		case hostFile:
			limit = 32 << 20
		case dllFile:
			limit = 8 << 20
		}
		data, e := read(pluginFolder+name, limit)
		if e != nil {
			return nil, e
		}
		if name == hostFile || name == dllFile {
			if !windowsImage(data, name == dllFile) {
				return nil, errArchive
			}
			if name == hostFile && !bytes.Contains(data, marker) {
				return nil, errArchive
			}
		}
		out[name] = data
	}
	return out, nil
}

// Only inspect the fixed header fields. No loading or executing staged images.
func windowsImage(data []byte, dll bool) bool {
	if len(data) < 64 || string(data[:2]) != "MZ" {
		return false
	}
	off := binary.LittleEndian.Uint32(data[60:64])
	if off < 64 || int64(off)+26 > int64(len(data)) {
		return false
	}
	hdr := data[off:]
	u16 := binary.LittleEndian.Uint16
	return string(hdr[:4]) == "PE\x00\x00" && u16(hdr[4:]) == 0x8664 &&
		u16(hdr[24:]) == 0x20b && u16(hdr[22:])&2 != 0 && (u16(hdr[22:])&0x2000 != 0) == dll
}
