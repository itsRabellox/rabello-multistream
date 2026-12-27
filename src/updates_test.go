// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type gitStub func(*http.Request) (*http.Response, error)

func (f gitStub) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func reply(code int, b []byte) *http.Response {
	return &http.Response{StatusCode: code, Body: io.NopCloser(bytes.NewReader(b)), ContentLength: int64(len(b)), Header: http.Header{}}
}

func TestUpdateFeed(t *testing.T) {
	if !newer("0.10.0", "0.9.99") || !newer("2.0.0", "1.90.20") || !newer("1.1.10", "1.1.2") {
		t.Fatal("numeric ordering")
	}
	for _, v := range []string{"0.2.0", "0.3.0", "0.03.2", "1.0.0-beta", "1.0.0/../x", "3.4", "v1.0.0", "9.-2.1", "1.0.1.1", "999999999999.0.0"} {
		if newer(v, "0.3.0") {
			t.Fatal("invalid or older version", v)
		}
	}
	payload := []byte("real bytes")
	id := fmt.Sprintf("%x", sha1.Sum(append([]byte(fmt.Sprintf("blob %d\x00", len(payload))), payload...)))
	listing := fmt.Sprintf(`{"tree":[
     {"path":"Rabello-Multistream-0.9.0-Windows-x64.zip","type":"blob","mode":"100644"},
     {"path":"Rabello-Multistream-0.10.0-Windows-x64.zip","type":"blob","mode":"100644","size":%d,"sha":"%s"},
     {"path":"Rabello-Multistream-2.0.0-Windows-x64.zip","type":"blob","mode":"120000"},
     {"path":"Rabello-Multistream-5.0.0-rc-Windows-x64.zip","type":"blob","mode":"100644"},
     {"path":"Rabello-Multistream-3.1.0-Windows-x86.zip","type":"blob","mode":"100644"}]}`, len(payload), id)
	c := updateClient()
	c.Transport = gitStub(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Authorization") != "Bearer demo" || r.Method != "GET" {
			t.Fatal("missing auth")
		}
		switch r.URL.String() {
		case githubRoot + "trees/main":
			return reply(200, []byte(listing)), nil
		case githubRoot + "blobs/" + id:
			if r.Header.Get("Accept") != "application/vnd.github.raw+json" {
				t.Fatal("media type")
			}
			return reply(200, payload), nil
		}
		t.Fatal("unexpected URL")
		return nil, errNetwork
	})
	ctx := context.Background()
	v, entry, e := latest(ctx, c, "demo", "0.3.0")
	if e != nil || v != "0.10.0" {
		t.Fatal(v, e)
	}
	if b, e := download(ctx, c, "demo", entry); e != nil || !bytes.Equal(b, payload) {
		t.Fatal(e)
	}
	payload[0] ^= 1
	if _, e = download(ctx, c, "demo", entry); e != errArchive {
		t.Fatal("corrupted Git blob accepted")
	}
	if v, _, e = latest(ctx, c, "demo", "2.1.0"); e != nil || v != "2.1.0" {
		t.Fatal("downgrade")
	}
	entry.Size = zipLimit + 1
	if _, e = download(ctx, c, "demo", entry); e != errArchive {
		t.Fatal("too large")
	}
	for _, code := range []int{301, 401, 403, 404, 500} {
		calls := 0
		c.Transport = gitStub(func(r *http.Request) (*http.Response, error) {
			calls++
			x := reply(code, []byte("never echo demo"))
			x.Header.Set("Location", "https://other.invalid/token")
			return x, nil
		})
		if _, _, e = latest(ctx, c, "demo", "1.0.0"); e == nil || strings.Contains(e.Error(), "demo") || calls != 1 {
			t.Fatal("redirect or error handling", code)
		}
	}
}

func TestUpdateSettings(t *testing.T) {
	a := fake(io.Discard)
	token := "github_pat_" + strings.Repeat("x", 20)
	if _, e := a.act(Request{Op: "set-auto", Secret: "invalid"}); e == nil {
		t.Fatal("token validation")
	}
	if r := post(a, "{\"Op\":\"set-auto\"}", "bad", origin); r.Code != 401 {
		t.Fatal("unpaired")
	}
	before := a.vault.Session
	result := must(t, a, Request{Op: "set-auto", Secret: token})
	encoded, _ := json.Marshal(result)
	if bytes.Contains(encoded, []byte(token)) || a.vault.GitHubToken != token || !a.updateView().Enabled {
		t.Fatal("token handling")
	}
	must(t, a, Request{Op: "check-now"})
	a.updater.ready.Version = "9.1.2"
	must(t, a, Request{Op: "disable-auto"})
	if a.updateView().Enabled || a.updateView().Ready != "" || a.vault.Session != before {
		t.Fatal("opt out")
	}
	if _, e := a.act(Request{Op: "check-now"}); e == nil {
		t.Fatal("check without credentials")
	}
}

// Fake image headers avoid executing any binary or calling a real provider.
func fixture(t *testing.T, version, defect string) []byte {
	t.Helper()
	marker := []byte(version + "\n")
	buf := new(bytes.Buffer)
	z := zip.NewWriter(buf)
	var sums strings.Builder
	add := func(name string, b []byte) {
		f, e := z.Create(zipFolder + name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = f.Write(b); e != nil {
			t.Fatal(e)
		}
		fmt.Fprintf(&sums, "%s  %s\n", digest(b), name)
	}
	add("src/version.txt", marker)
	for _, key := range files {
		if key == defect {
			continue
		}
		b := []byte("locale " + key)
		if key == hostFile || key == dllFile {
			b = make([]byte, 256)
			copy(b, "MZ")
			b[60] = 64
			copy(b[64:], "PE\x00\x00")
			binary.LittleEndian.PutUint16(b[68:], 0x8664)
			binary.LittleEndian.PutUint16(b[88:], 0x20b)
			b[86] = 2
			if key == dllFile {
				b[87] = 0x20
			}
			if defect == "x86" {
				b[68] = 0
			}
			if defect != "stale" {
				copy(b[130:], marker)
			}
		}
		add(pluginFolder+key, b)
	}
	add("Atualizar.cmd", []byte("this should NOT be installed"))
	if defect == "path" {
		add("../evil", []byte("unsafe"))
	}
	if defect == "duplicate" {
		add(pluginFolder+hostFile, []byte("duplicate"))
	}
	check := sums.String()
	if defect == "checksum" {
		check = strings.Repeat("0", 64) + check[64:]
	}
	add("SHA256.txt", []byte(check))
	if e := z.Close(); e != nil {
		t.Fatal(e)
	}
	return buf.Bytes()
}

func TestPackageChecks(t *testing.T) {
	for _, defect := range []string{"x86", "stale", "checksum", "duplicate", "path", dllFile, hostFile, "data/locale/en-US.ini"} {
		if _, e := unpack(fixture(t, "1.9.0", defect), "1.9.0"); e == nil {
			t.Fatal("accepted", defect)
		}
	}
	if _, e := unpack(fixture(t, "1.9.0", ""), "1.9.1"); e == nil {
		t.Fatal("version mismatch")
	}
	if _, e := unpack([]byte("bad zip"), "0.3.1"); e == nil {
		t.Fatal("corrupt")
	}
}

func TestUpdateRollbackAndInstall(t *testing.T) {
	root, cache := t.TempDir(), t.TempDir()
	old := []byte("original")
	for _, name := range append([]string{workerFile}, files...) {
		dst := filepath.Join(root, name)
		if os.MkdirAll(filepath.Dir(dst), 0700) != nil || os.WriteFile(dst, old, 0600) != nil {
			t.Fatal("setup")
		}
	}
	archive := fixture(t, "99.4.1", "")
	if os.WriteFile(filepath.Join(cache, readyFile), archive, 0600) != nil {
		t.Fatal("cache")
	}
	p := pendingUpdate{"99.4.1", digest(archive), digest(old)}
	payload, e := unpack(archive, p.Version)
	if e != nil {
		t.Fatal(e)
	}
	yes := func() bool { return true }
	if applyPackage(root, cache, p, func() bool { return false }) == nil {
		t.Fatal("replaced while busy")
	}
	bad := p
	bad.Hash = digest([]byte("bad"))
	if applyPackage(root, cache, bad, yes) == nil {
		t.Fatal("tamper")
	}
	bad = p
	bad.Version = version
	if applyPackage(root, cache, bad, yes) == nil {
		t.Fatal("same version")
	}
	if install(root, payload, "other", yes, os.Rename) == nil {
		t.Fatal("changed installed version")
	}
	for fail := 1; fail <= len(files); fail++ {
		i := 0
		move := func(src, dst string) error {
			i++
			if i == fail {
				return os.ErrPermission
			}
			return os.Rename(src, dst)
		}
		if install(root, payload, p.Previous, yes, move) == nil {
			t.Fatal("move error")
		}
		for _, key := range files {
			got, e := os.ReadFile(filepath.Join(root, key))
			if e != nil || !bytes.Equal(old, got) {
				t.Fatal("rollback", fail, key)
			}
		}
	}
	if e := applyPackage(root, cache, p, yes); e != nil {
		t.Fatal(e)
	}
	for _, key := range files {
		got, e := os.ReadFile(filepath.Join(root, key))
		if e != nil || !bytes.Equal(payload[key], got) {
			t.Fatal("install", key)
		}
	}
	if _, e = os.Stat(filepath.Join(root, "Atualizar.cmd")); !os.IsNotExist(e) {
		t.Fatal("extracted script")
	}
}

func TestBuiltPackage(t *testing.T) {
	name := os.Getenv("RABELLO_TEST_PACKAGE")
	if name == "" {
		t.Skip("optional release check")
	}
	raw, e := os.ReadFile(name)
	if e != nil {
		t.Fatal(e)
	}
	data, e := unpack(raw, version)
	if e != nil {
		t.Fatal(e)
	}
	for _, key := range files {
		local, e := os.ReadFile(filepath.Join("..", pluginFolder, key))
		if e != nil || !bytes.Equal(local, data[key]) {
			t.Fatal(key, "differs")
		}
	}
}

// Start the test process in a disposable Windows-shaped installation. Both the
// GitHub responses and process-exit signal are local. No network or real OBS.
func TestAutomaticLifecycle(t *testing.T) {
	const flag = "RABELLO_TEST_CHILD"
	if os.Getenv(flag) != "1" {
		base := t.TempDir()
		root := filepath.Join(base, "obs-studio", "plugins", "rabello-multistream")
		exe, e := os.Executable()
		if e != nil {
			t.Fatal(e)
		}
		b, e := os.ReadFile(exe)
		if e != nil {
			t.Fatal(e)
		}
		for _, name := range files {
			target := filepath.Join(root, name)
			if e = os.MkdirAll(filepath.Dir(target), 0700); e != nil {
				t.Fatal(e)
			}
			content := []byte("old")
			if name == hostFile {
				content = b
			}
			if e = os.WriteFile(target, content, 0700); e != nil {
				t.Fatal(e)
			}
		}
		cmd := exec.Command(filepath.Join(root, hostFile), "-test.run=^TestAutomaticLifecycle$")
		cmd.Env = append(os.Environ(), flag+"=1", "ProgramData="+base, "XDG_CACHE_HOME="+base, "LocalAppData="+base)
		if out, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("%v %s", e, out)
		}
		return
	}
	raw := fixture(t, "99.3.1", "")
	sha := fmt.Sprintf("%x", sha1.Sum(append([]byte(fmt.Sprintf("blob %d\x00", len(raw))), raw...)))
	tree := fmt.Sprintf("{\"tree\":[{\"path\":\"Rabello-Multistream-99.3.1-Windows-x64.zip\",\"size\":%d,\"sha\":\"%s\",\"mode\":\"100644\",\"type\":\"blob\"}]}", len(raw), sha)
	http.DefaultTransport = gitStub(func(r *http.Request) (*http.Response, error) {
		switch r.URL.String() {
		case githubRoot + "trees/main":
			return reply(200, []byte(tree)), nil
		case githubRoot + "blobs/" + sha:
			return reply(200, raw), nil
		default:
			return nil, errNetwork
		}
	})
	a := &App{vault: Vault{GitHubToken: "pretend"}}
	a.beginUpdates()
	deadline := time.Now().Add(12 * time.Second)
	var p pendingUpdate
	for {
		a.mu.Lock()
		v := a.updateView()
		p = a.updater.ready
		a.mu.Unlock()
		if !v.Busy {
			if v.Ready != "99.3.1" || p.Hash != digest(raw) {
				t.Fatalf("staging failed %+v", v)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("timeout")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if e := applyPackage(pluginRoot(), cacheDir(), p, func() bool { return false }); e == nil {
		t.Fatal("OBS still running")
	}
	if b, _ := os.ReadFile(filepath.Join(pluginRoot(), dllFile)); string(b) != "old" {
		t.Fatal("live interrupted")
	}
	if e := applyPackage(pluginRoot(), cacheDir(), p, func() bool { return true }); e != nil {
		t.Fatal(e)
	}
	if b, _ := os.ReadFile(filepath.Join(pluginRoot(), dllFile)); string(b) == "old" {
		t.Fatal("no installation")
	}
}
