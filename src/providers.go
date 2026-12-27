// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Each authorization is for a single import. Only the selected destination is
// saved. Developer secrets, verifiers and provider tokens stay out of the vault.
type provider struct {
	authorize, token, callback, scopes, app, dashboard string
}

const twitchServer = "rtmps://ingest.global-contribute.live-video.net/app"
const localCallback = "http://localhost:18376"

var providers = map[string]provider{
	"Twitch":  {"https://id.twitch.tv/oauth2/authorize", "https://id.twitch.tv/oauth2/token", localCallback + "/login/twitch", "channel:read:stream_key", "https://dev.twitch.tv/console/apps", "https://dashboard.twitch.tv/settings/stream"},
	"Kick":    {"https://id.kick.com/oauth/authorize", "https://id.kick.com/oauth/token", localCallback + "/login/kick", "channel:read streamkey:read", "https://kick.com/settings/developer", "https://dashboard.kick.com/channel/stream"},
	"YouTube": {"https://accounts.google.com/o/oauth2/v2/auth", "https://oauth2.googleapis.com/token", origin + "/", "https://www.googleapis.com/auth/youtube.readonly", "https://console.cloud.google.com/apis/credentials", "https://www.youtube.com/live_dashboard"},
	"TikTok":  {"https://www.tiktok.com/v2/auth/authorize/", "https://open.tiktokapis.com/v2/oauth/token/", origin + "/login/tiktok/", "user.info.basic", "https://developers.tiktok.com/apps/", "https://livecenter.tiktok.com/"},
}

type importFlow struct {
	platform, client, secret, verifier, state, id, status, message string
	expires                                                        time.Time
	choices                                                        []Channel
}
type loginView struct {
	ID, Platform, Status, Message string
	Choices                       []string
	NeedKey                       []bool
}

func (a *App) loginView() *loginView {
	f := a.login
	if f == nil {
		return nil
	}
	if time.Now().After(f.expires) {
		a.login = nil
		return nil
	}
	v := &loginView{ID: f.id, Platform: f.platform, Status: f.status, Message: f.message}
	for _, c := range f.choices {
		v.Choices = append(v.Choices, c.Label)
		v.NeedKey = append(v.NeedKey, c.Key == "")
	}
	return v
}
func (f *importFlow) authURL() string {
	p := providers[f.platform]
	sum := sha256.Sum256([]byte(f.verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	field := "client_id"
	if f.platform == "TikTok" {
		challenge = hex.EncodeToString(sum[:])
		field = "client_key"
	}
	q := url.Values{field: {f.client}, "scope": {p.scopes}, "redirect_uri": {p.callback}, "response_type": {"code"}, "state": {f.state}, "code_challenge": {challenge}, "code_challenge_method": {"S256"}}
	if f.platform == "YouTube" {
		q.Set("prompt", "select_account")
	}
	if f.platform == "Twitch" {
		q.Set("force_verify", "true")
	}
	return p.authorize + "?" + q.Encode()
}
func (a *App) beginImport(q Request) error {
	if _, ok := providers[q.Platform]; !ok {
		return errors.New("Escolha uma plataforma.")
	}
	if q.Client == "" || len(q.Client) > 250 || len(q.Secret) > 500 || strings.ContainsAny(q.Client+q.Secret, " \t\r\n\x00") || (q.Platform != "Twitch" && q.Secret == "") {
		return errors.New("Confira as credenciais do aplicativo da plataforma.")
	}
	if q.Platform == "Twitch" {
		q.Secret = ""
	}
	f := &importFlow{platform: q.Platform, client: q.Client, secret: q.Secret, verifier: random(), state: random(), id: random(), status: "waiting", expires: time.Now().Add(8 * time.Minute)}
	if !a.simulator {
		if err := openLink(f.authURL()); err != nil {
			return err
		}
	}
	a.login = f
	a.state = ""
	a.pending = Link{}
	return nil
}
func providerCall(platform string, req *http.Request, dst any) error {
	resp, e := netClient.Do(req)
	if e != nil {
		return fmt.Errorf("Falha de rede ao consultar %s.", platform)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		hint := "Confira o aplicativo, o endereço de retorno e as permissões."
		switch resp.StatusCode {
		case 403:
			hint = "Confira o acesso à transmissão e as permissões do aplicativo."
		case 429:
			hint = "Aguarde um pouco antes de tentar novamente."
		}
		return fmt.Errorf("%s respondeu com o código %d. %s", platform, resp.StatusCode, hint)
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 3<<20)).Decode(dst) != nil {
		return fmt.Errorf("Resposta incompleta de %s.", platform)
	}
	return nil
}
func (f importFlow) readChannels(code string) ([]Channel, error) {
	p := providers[f.platform]
	field := "client_id"
	if f.platform == "TikTok" {
		field = "client_key"
	}
	v := url.Values{field: {f.client}, "redirect_uri": {p.callback}, "grant_type": {"authorization_code"}, "code_verifier": {f.verifier}, "code": {code}}
	if f.platform != "Twitch" {
		v.Set("client_secret", f.secret)
	}
	req, _ := http.NewRequest("POST", p.token, strings.NewReader(v.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var token struct {
		Value string `json:"access_token"`
	}
	if e := providerCall(f.platform, req, &token); e != nil {
		return nil, e
	}
	if token.Value == "" {
		return nil, errors.New("Autorização incompleta. Tente entrar de novo.")
	}
	get := func(endpoint string, out any) error {
		r, _ := http.NewRequest("GET", endpoint, nil)
		r.Header.Set("Authorization", "Bearer "+token.Value)
		if f.platform == "Twitch" {
			r.Header.Set("Client-Id", f.client)
		}
		return providerCall(f.platform, r, out)
	}
	var list []Channel
	add := func(label, server, key string) {
		label = strings.TrimSpace(strings.Map(func(c rune) rune {
			if unicode.IsControl(c) || unicode.In(c, unicode.Cf) {
				return -1
			}
			return c
		}, label))
		if label == "" {
			return
		}
		if len([]rune(label)) > 110 {
			label = string([]rune(label)[:110])
		}
		if !validServer(server) || !validKey(key) {
			server = ""
			key = ""
		}
		list = append(list, Channel{ID: "a" + random()[:14], Platform: f.platform, Label: label, Server: server, Key: key, Imported: true})
	}
	switch f.platform {
	case "Twitch":
		var user struct {
			ID     string `json:"user_id"`
			Client string `json:"client_id"`
			Login  string
			Scopes []string
		}
		if err := get("https://id.twitch.tv/oauth2/validate", &user); err != nil {
			return nil, err
		}
		if user.ID == "" || user.Client != f.client || !slices.Contains(user.Scopes, "channel:read:stream_key") {
			return nil, errors.New("A Twitch não confirmou o acesso à chave deste canal.")
		}
		var res struct {
			Data []struct {
				Key string `json:"stream_key"`
			}
		}
		if err := get("https://api.twitch.tv/helix/streams/key?broadcaster_id="+url.QueryEscape(user.ID), &res); err != nil {
			return nil, err
		}
		if len(res.Data) == 1 && user.Login != "" {
			add("@"+user.Login, twitchServer, res.Data[0].Key)
		}
	case "Kick":
		var res struct {
			Data []struct {
				Slug   string
				Stream struct{ URL, Key string }
			}
		}
		if err := get("https://api.kick.com/public/v1/channels", &res); err != nil {
			return nil, err
		}
		if len(res.Data) == 1 && res.Data[0].Slug != "" {
			c := res.Data[0]
			add("@"+c.Slug, c.Stream.URL, c.Stream.Key)
		}
	case "TikTok":
		var res struct {
			Data struct {
				User struct {
					Name string `json:"display_name"`
					ID   string `json:"open_id"`
				}
			}
		}
		if err := get("https://open.tiktokapis.com/v2/user/info/?fields=open_id,display_name", &res); err != nil {
			return nil, err
		}
		if res.Data.User.ID != "" {
			add(res.Data.User.Name, "", "")
		}
	case "YouTube":
		const yt = "https://youtube.googleapis.com/youtube/v3/"
		var owner struct {
			Items []struct {
				ID      string
				Snippet struct{ Title string }
			}
		}
		if err := get(yt+"channels?part=snippet&mine=true", &owner); err != nil {
			return nil, err
		}
		if len(owner.Items) != 1 || owner.Items[0].ID == "" {
			return nil, errors.New("Selecione uma conta que tenha um canal no YouTube.")
		}
		ch := owner.Items[0]
		var result struct {
			Items []struct {
				ID      string
				Snippet struct{ Title, ChannelID string }
				CDN     struct {
					IngestionType string
					IngestionInfo struct{ RtmpsIngestionAddress, StreamName string }
				}
			}
		}
		if err := get(yt+"liveStreams?part=snippet,cdn&mine=true&maxResults=50", &result); err != nil {
			return nil, err
		}
		for i, c := range result.Items {
			info := c.CDN.IngestionInfo
			if c.Snippet.ChannelID != ch.ID || c.CDN.IngestionType != "rtmp" || !strings.HasPrefix(info.RtmpsIngestionAddress, "rtmps://") || !validServer(info.RtmpsIngestionAddress) || !validKey(info.StreamName) {
				continue
			}
			name := strings.TrimSpace(c.Snippet.Title)
			if name == "" {
				name = fmt.Sprintf("Transmissão %d", i+1)
			}
			add(ch.Snippet.Title+" · "+name, info.RtmpsIngestionAddress, info.StreamName)
		}
		if len(list) == 0 {
			add(ch.Snippet.Title, "", "")
		}
	}
	if len(list) == 0 {
		return nil, errors.New("Não foi possível identificar um canal. Confira o perfil autorizado.")
	}
	return list, nil
}
func (a *App) importCallback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	a.mu.Lock()
	f := a.login
	q := r.URL.Query()
	if f == nil || f.status != "waiting" || f.state == "" || f.state != q.Get("state") || providers[f.platform].callback != "http://"+r.Host+r.URL.Path || time.Now().After(f.expires) || a.active != nil || a.last.mode != 0 {
		a.mu.Unlock()
		http.Error(w, "Login inválido ou vencido. Volte ao OBS e tente de novo.", 403)
		return
	}
	copyFlow := *f
	f.client = ""
	f.secret = ""
	f.state = ""
	f.verifier = ""
	f.status = "loading"
	a.nonce = ""
	a.mu.Unlock()
	var choices []Channel
	var err error
	if q.Get("code") == "" || q.Has("error") {
		err = errors.New("Autorização cancelada. Nenhum canal foi alterado.")
	} else {
		choices, err = copyFlow.readChannels(q.Get("code"))
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.login != f || time.Now().After(f.expires) || a.active != nil || a.last.mode != 0 {
		http.Error(w, "Login encerrado. Nenhum canal foi salvo.", 409)
		return
	}
	if err != nil {
		f.status = "error"
		f.message = err.Error()
		fmt.Fprint(w, f.message, " Volte ao painel do OBS.")
		return
	}
	f.status = "ready"
	f.choices = choices
	f.expires = time.Now().Add(5 * time.Minute)
	fmt.Fprint(w, f.platform, " autorizou o acesso. Volte ao painel Rabello no OBS para conferir e salvar o canal. Você pode fechar esta aba.")
}
func (a *App) saveImport(q Request, v Vault) error {
	f := a.login
	if f == nil || f.id != q.ID || f.status != "ready" || time.Now().After(f.expires) || q.Choice < 0 || q.Choice >= len(f.choices) {
		return errors.New("Seleção vencida. Faça login novamente.")
	}
	c := f.choices[q.Choice]
	idx := slices.IndexFunc(v.Channels, func(old Channel) bool { return old.Platform == c.Platform && old.Imported })
	if idx >= 0 {
		v.Channels[idx] = c
	} else {
		v.Channels = append(v.Channels, c)
	}
	if err := a.save(v); err != nil {
		return err
	}
	a.login = nil
	a.notice = c.Platform + " salvo. Marque o canal para transmitir."
	if c.Key == "" {
		a.notice = "Perfil salvo. Adicione a URL e a chave de " + c.Platform + " para transmitir."
	}
	return nil
}
