// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func fake(w io.Writer) *App {
	a := &App{simulator: true, pipe: w, vault: Vault{Session: random(), Rate: 4500, Title: "Noite de jogos"}}
	a.input("STATE 0 0 1 31 0 0")
	return a
}
func must(t *testing.T, a *App, q Request) any {
	t.Helper()
	v, e := a.act(q)
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func post(a *App, op, token, org string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", origin+"/rpc", strings.NewReader(op))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", org)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)
	return w
}
func TestGuard(t *testing.T) {
	a := fake(io.Discard)
	ok := "{\"Op\":\"view\"}"
	if post(a, ok, a.vault.Session, "https://example.org").Code != 403 {
		t.Fatal("origin")
	}
	if post(a, ok, "", origin).Code != 401 {
		t.Fatal("token")
	}
	a.rotate()
	a.input("PAIR")
	oldToken := a.vault.Session
	var secret = a.pin
	req := fmt.Sprintf("{\"Op\":\"pair\",\"Pin\":%q}", secret)
	if !strings.Contains(post(a, req, "", origin).Body.String(), a.vault.Session) {
		t.Fatal("pair")
	}
	if strings.Contains(post(a, req, "", origin).Body.String(), a.vault.Session) {
		t.Fatal("PIN replay")
	}
	if post(a, ok, a.vault.Session, origin).Code != 200 {
		t.Fatal("authorized")
	}
	if post(a, ok, oldToken, origin).Code != 401 {
		t.Fatal("prior pairing")
	}
	pairedToken := a.vault.Session
	must(t, a, Request{Op: "unpair"})
	if post(a, ok, pairedToken, origin).Code != 401 {
		t.Fatal("session not revoked")
	}
	if restreamServer("rtmps://wrong.tld/live") || restreamServer("rtmp://a.restream.io/live") || validServer("rtmps://a.com/live?q=1") || validKey("a\nb") {
		t.Fatal("endpoints")
	}
}
func TestLocalAndMain(t *testing.T) {
	var b bytes.Buffer
	a := fake(&b)
	if _, e := a.plan(); e == nil {
		t.Fatal("empty")
	}
	must(t, a, Request{Op: "toggle", ID: "obs", Platform: "Twitch", On: true})
	must(t, a, Request{Op: "key", Platform: "Kick", Key: "dummy-key", Server: "rtmps://kick.invalid/live"})
	must(t, a, Request{Op: "key", Platform: "YouTube", Key: "off-key", Server: "rtmps://youtube.invalid/live"})
	prev := must(t, a, Request{Op: "review"}).(map[string]any)
	must(t, a, Request{Op: "toggle", ID: a.vault.Channels[0].ID, On: true})
	if _, err := a.act(Request{Op: "start", Nonce: prev["Nonce"].(string)}); err == nil {
		t.Fatal("old selection accepted")
	}
	must(t, a, Request{Op: "review"})
	nonce := a.nonce
	must(t, a, Request{Op: "start", Nonce: nonce})
	if !strings.HasPrefix(b.String(), "START 1 1 1 4500 0 ") || !strings.Contains(b.String(), fmt.Sprintf("%x", "dummy-key")) || strings.Contains(b.String(), fmt.Sprintf("%x", "off-key")) {
		t.Fatal("wrong targets")
	}
	if _, e := a.act(Request{Op: "start", Nonce: nonce}); e == nil {
		t.Fatal("double start")
	}
	a.input("STATE 1 1 1 31 2 1 3")
	v := a.view()
	if !v.Active || v.Rows[0].Status != 2 || v.Rows[1].Status != 3 || v.Rows[2].Status != 0 {
		t.Fatal(v)
	}
	data, _ := json.Marshal(v)
	if bytes.Contains(data, []byte("dummy-key")) || bytes.Contains(data, []byte(a.vault.Session)) {
		t.Fatal("secrets")
	}
	must(t, a, Request{Op: "stop"})
	if !strings.HasSuffix(b.String(), "STOP\n") {
		t.Fatal("stop")
	}
	a.input("STATE 1 0 1 31 0 0")
	if a.view().Active {
		t.Fatal("still busy")
	}
	a.input("STATE 1 0 2 31 0 0")
	if a.vault.Primary != 0 {
		t.Fatal("profile change")
	}
	a.input("STATE 1 0 1 31 6 0")
	if _, err := a.plan(); err == nil {
		t.Fatal("outside stream")
	}
}
func TestOAuthAndDestinationFence(t *testing.T) {
	var sent bool
	var altered bool
	var refreshed bool
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path != "/oauth/token" && path != "/v2/platform/all" && r.Header.Get("Authorization") != "Bearer own" {
			t.Error("bad auth")
		}
		switch path {
		case "/oauth/token":
			if id, pw, ok := r.BasicAuth(); !ok || id != "client" || pw != "private" {
				t.Error("client credentials")
			}
			if r.FormValue("grant_type") == "refresh_token" {
				refreshed = true
			}
			fmt.Fprint(w, `{"access_token":"own","refresh_token":"new","expires_in":3600}`)
		case "/v2/user/channels":
			fmt.Fprint(w, `{"channels":[{"id":847,"platformId":78,"displayName":"Rabello"},{"id":865,"platformId":1,"displayName":"Other"}]}`)
		case "/v2/platform/all":
			fmt.Fprint(w, `[{"id":78,"name":"TikTok LIVE"},{"id":1,"name":"Twitch"}]`)
		case "/v2/user/events/upcoming":
			if r.Method != "GET" || r.URL.Query().Get("source") != "2" || r.URL.Query().Get("scheduled") != "false" {
				t.Error("filter")
			}
			fmt.Fprint(w, `[{"id":"test-event","title":"Noite de jogos","status":"upcoming","scheduledFor":null,"destinations":[{"channelId":847}]}]`)
		case "/v2/user/events/test-event":
			if altered {
				fmt.Fprint(w, `{"id":"test-event","title":"Noite de jogos","status":"upcoming","destinations":[{"channelId":865}]}`)
			} else {
				fmt.Fprint(w, `{"id":"test-event","title":"Noite de jogos","status":"upcoming","destinations":[{"channelId":847}]}`)
			}
		case "/v2/user/events/test-event/streamKey":
			sent = true
			fmt.Fprint(w, `{"streamKey":"example-key"}`)
		default:
			t.Errorf("unexpected %s", path)
		}
	}))
	defer mock.Close()
	before := apiRoot
	apiRoot = mock.URL
	defer func() { apiRoot = before }()
	var out bytes.Buffer
	a := fake(&out)
	a.pending = Link{Client: "client", Secret: "private", Server: "rtmps://example.restream.io/live"}
	a.state = random()
	a.expire = time.Now().Add(time.Minute)
	cb := func(s string) int {
		w := httptest.NewRecorder()
		a.ServeHTTP(w, httptest.NewRequest("GET", origin+"/retorno?code=demo&state="+s, nil))
		return w.Code
	}
	if cb("bad") != 403 || cb(a.state) != 200 || cb("") != 403 {
		t.Fatal("OAuth state")
	}
	if len(a.vault.Channels) != 2 || a.vault.Channels[0].Platform != "TikTok" {
		t.Fatal(a.notice)
	}
	a.vault.Linked.Access.Until = 1
	must(t, a, Request{Op: "sync"})
	if !refreshed {
		t.Fatal("no refresh")
	}
	must(t, a, Request{Op: "toggle", ID: "r847", On: true})
	altered = true
	must(t, a, Request{Op: "review"})
	if _, e := a.act(Request{Op: "start", Nonce: a.nonce}); e == nil || sent || out.Len() > 0 {
		t.Fatal("did not block wrong destination")
	}
	altered = false
	must(t, a, Request{Op: "review"})
	must(t, a, Request{Op: "start", Nonce: a.nonce})
	if !sent || !strings.HasPrefix(out.String(), "START 1 0 1 ") {
		t.Fatal("REST output")
	}
}
func TestSimulator(t *testing.T) {
	if os.Getenv("RABELLO_SIM") != "1" {
		t.Skip("Open only for the UI test")
	}
	reader, w := io.Pipe()
	netClient.Transport = fakePlatforms{}
	a := fake(w)
	a.pin = "23456789"
	a.input("PAIR")
	go func() {
		sc := bufio.NewScanner(reader)
		seq, n, own := 0, 0, 0
		for sc.Scan() {
			x := strings.Fields(sc.Text())
			if x[0] == "START" {
				seq, _ = strconv.Atoi(x[1])
				n, _ = strconv.Atoi(x[3])
				own = 0
				if x[2] != "0" {
					own = 2
				}
			} else if x[0] == "STOP" {
				n = 0
				own = 0
			} else {
				continue
			}
			mode := btoi(n+own > 0)
			a.input(fmt.Sprintf("STATE %d %d 1 31 %d %d", seq, mode, own, n) + strings.Repeat(" 2", n))
		}
	}()
	go func() {
		for {
			time.Sleep(time.Second)
			a.mu.Lock()
			a.last.at = time.Now()
			a.mu.Unlock()
		}
	}()
	go simulationLogins(a)
	if err := http.ListenAndServe(host, a); err != nil {
		t.Fatal(err)
	}
}
