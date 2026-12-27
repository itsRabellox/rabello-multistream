// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

type fakePlatforms struct{}

func (fakePlatforms) RoundTrip(r *http.Request) (*http.Response, error) {
	var body string
	if r.Method == "POST" {
		if r.FormValue("code") != "test-code" || len(r.FormValue("code_verifier")) != 64 || r.FormValue("grant_type") != "authorization_code" {
			return nil, errors.New("bad authorization code")
		}
		ok := false
		for name, p := range providers {
			if p.token == r.URL.String() && p.callback == r.FormValue("redirect_uri") {
				field := "client_id"
				if name == "TikTok" {
					field = "client_key"
				}
				ok = r.FormValue(field) == "client-demo" && ((name == "Twitch" && r.FormValue("client_secret") == "") || (name != "Twitch" && r.FormValue("client_secret") == "private-demo"))
			}
		}
		if !ok {
			return nil, errors.New("unexpected form")
		}
		body = `{"access_token":"token-demo","refresh_token":"refresh-demo","expires_in":5400}`
	} else {
		if r.Header.Get("Authorization") != "Bearer token-demo" {
			return nil, errors.New("bad auth")
		}
		switch r.URL.String() {
		case "https://id.twitch.tv/oauth2/validate":
			body = `{"user_id":"87","login":"rabello","client_id":"client-demo","scopes":["channel:read:stream_key"]}`
		case "https://api.twitch.tv/helix/streams/key?broadcaster_id=87":
			if r.Header.Get("Client-Id") != "client-demo" {
				return nil, errors.New("missing client")
			}
			body = `{"data":[{"stream_key":"test-key-twitch"}]}`
		case "https://api.kick.com/public/v1/channels":
			body = `{"data":[{"slug":"rabello","stream":{"key":"test-key-kick","url":"rtmps://kick.invalid/live"}}]}`
		case "https://open.tiktokapis.com/v2/user/info/?fields=open_id,display_name":
			body = `{"data":{"user":{"open_id":"1081","display_name":"Rabello"}}}`
		case "https://youtube.googleapis.com/youtube/v3/channels?part=snippet&mine=true":
			body = `{"items":[{"id":"a","snippet":{"title":"Rabello"}}]}`
		case "https://youtube.googleapis.com/youtube/v3/liveStreams?part=snippet,cdn&mine=true&maxResults=50":
			body = `{"items":[{"id":"a1","snippet":{"channelId":"a","title":"Principal"},"cdn":{"ingestionType":"rtmp","ingestionInfo":{"rtmpsIngestionAddress":"rtmps://stream.invalid/live2","streamName":"test-key-principal"}}},{"id":"a2","snippet":{"channelId":"a","title":"Jogos"},"cdn":{"ingestionType":"rtmp","ingestionInfo":{"rtmpsIngestionAddress":"rtmps://stream.invalid/live2","streamName":"test-key-jogos"}}},{"id":"b2","snippet":{"channelId":"b","title":"Outro canal"},"cdn":{"ingestionType":"rtmp","ingestionInfo":{"rtmpsIngestionAddress":"rtmps://stream.invalid/live2","streamName":"never-use"}}}]}`
		default:
			return nil, errors.New("unexpected URL")
		}
	}
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}
func fakeCallback(a *App, path, state string) int {
	w := httptest.NewRecorder()
	a.ServeHTTP(w, httptest.NewRequest("GET", path+"?code=test-code&state="+state, nil))
	return w.Code
}
func fakeLogin(p string) Request {
	return Request{Op: "platform-login", Platform: p, Client: "client-demo", Secret: "private-demo"}
}
func TestLoginImports(t *testing.T) {
	base := netClient.Transport
	netClient.Transport = fakePlatforms{}
	defer func() { netClient.Transport = base }()
	for _, p := range platforms[1:] {
		t.Run(p, func(t *testing.T) {
			var out bytes.Buffer
			a := fake(&out)
			must(t, a, Request{Op: "key", Platform: p, Label: "antiga", Server: "rtmps://old.invalid/app", Key: "antiga"})
			must(t, a, fakeLogin(p))
			f := a.login
			auth, _ := url.Parse(f.authURL())
			want := 43
			if p == "TikTok" {
				want = 64
			}
			if auth.Query().Get("state") != f.state || auth.Query().Get("redirect_uri") != providers[p].callback || len(auth.Query().Get("code_challenge")) != want || auth.Query().Get("code_challenge_method") != "S256" || strings.Contains(auth.String(), "private-demo") {
				t.Fatal("URI or PKCE")
			}
			target, state := providers[p].callback, f.state
			mismatch := providers["Twitch"].callback
			if mismatch == target {
				mismatch = providers["Kick"].callback
			}
			if fakeCallback(a, mismatch, state) != 403 || fakeCallback(a, target, "wrong") != 403 {
				t.Fatal("invalid callback")
			}
			if fakeCallback(a, target, state) != 200 || fakeCallback(a, target, state) != 403 || f.status != "ready" {
				t.Fatal("callback", f.status, f.message)
			}
			if f.secret != "" || f.verifier != "" || len(a.vault.Channels) != 1 {
				t.Fatal("saved early")
			}
			b, _ := json.Marshal(a.view())
			if strings.Contains(string(b), "test-key") || strings.Contains(string(b), "token-demo") {
				t.Fatal("leaked data")
			}
			idx := 0
			if p == "YouTube" {
				if len(f.choices) != 2 {
					t.Fatal("wrong channel selection")
				}
				idx = 1
			}
			if _, e := a.act(Request{Op: "import-login", ID: f.id, Choice: 21}); e == nil {
				t.Fatal("index check")
			}
			must(t, a, Request{Op: "import-login", ID: f.id, Choice: idx})
			if len(a.vault.Channels) != 2 || a.vault.Channels[0].Label != "antiga" || a.login != nil {
				t.Fatal("overwrote manual key")
			}
			c := a.vault.Channels[1]
			if c.On || c.Remote != 0 || !c.Imported {
				t.Fatal("initial state")
			}
			toggle := Request{Op: "toggle", ID: c.ID, Platform: p, On: true}
			if p == "TikTok" {
				if _, e := a.act(toggle); e == nil || !a.view().Rows[2].Missing {
					t.Fatal("missing key not blocked")
				}
				must(t, a, Request{Op: "key", ID: c.ID, Platform: p, Server: "rtmps://test.invalid/live", Key: "test-key-tiktok"})
			}
			must(t, a, toggle)
			must(t, a, Request{Op: "review"})
			must(t, a, Request{Op: "start", Nonce: a.nonce})
			if !strings.HasPrefix(out.String(), "START 1 0 1 4500 0 ") || (p == "YouTube" && a.vault.Channels[1].Key != "test-key-jogos") {
				t.Fatal("bad target")
			}
			saved, _ := json.Marshal(a.vault)
			if strings.Contains(string(saved), "token-demo") || strings.Contains(string(saved), "private-demo") {
				t.Fatal("persisted secret")
			}
		})
	}
}
func TestLoginCancellation(t *testing.T) {
	a := fake(io.Discard)
	must(t, a, fakeLogin("Kick"))
	f := a.login
	must(t, a, Request{Op: "cancel-login", ID: f.id})
	if fakeCallback(a, providers["Kick"].callback, f.state) != 403 {
		t.Fatal("cancel")
	}
	must(t, a, fakeLogin("Twitch"))
	a.login.expires = time.Now().Add(-time.Second)
	if a.view().Login != nil {
		t.Fatal("timeout")
	}
	if _, err := a.act(fakeLogin("other")); err == nil {
		t.Fatal("platform check")
	}
}

// Simulate the authorization site only in the local, test-only UI binary.
func simulationLogins(a *App) {
	for {
		time.Sleep(150 * time.Millisecond)
		a.mu.Lock()
		f := a.login
		var state, endpoint string
		if f != nil && f.status == "waiting" {
			state = f.state
			endpoint = providers[f.platform].callback
		}
		a.mu.Unlock()
		if state != "" {
			fakeCallback(a, endpoint, state)
		}
	}
}

func TestLegacyProfile(t *testing.T) {
	a := fake(io.Discard)
	var old Vault
	if e := json.Unmarshal([]byte(`{"Session":"demo","Rate":4500,"Primary":1,"Codec":0,"Channels":[{"ID":"existing","Platform":"Kick","Server":"rtmps://test.invalid/live","Key":"test-key","On":true,"Remote":0,"Label":"Rabello"}]}`), &old); e != nil {
		t.Fatal(e)
	}
	a.vault = old
	v := a.view()
	if !v.Rows[0].On || !v.Rows[1].On || v.Rows[1].Type != "key" || v.Rows[1].Missing || v.Login != nil {
		t.Fatal("profile not retained")
	}
	p, e := a.plan()
	if e != nil || len(p.local) != 1 || p.session.main != 1 {
		t.Fatal("legacy targets")
	}
}
