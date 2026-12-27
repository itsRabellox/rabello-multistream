// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Local confidential client for a single creator's own Restream app.
// Never distribute an app secret. Browser only receives the public authorization dialog.
var apiRoot = "https://api.restream.io"

const redirect = origin + "/retorno"

var netClient = &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

type Access struct {
	Token   string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	Seconds int64  `json:"expires_in"`
	Until   int64
}
type Link struct {
	Client, Secret, Server string
	Access                 Access
}
type Account struct {
	ID       int64  `json:"id"`
	Platform int    `json:"platformId"`
	Name     string `json:"displayName"`
	URL      string `json:"channelUrl"`
}

var validEvent = regexp.MustCompile("^[A-Za-z0-9-]{1,100}$")

func (l Link) authorize(state string) string {
	return apiRoot + "/login?" + url.Values{"response_type": {"code"}, "client_id": {l.Client}, "redirect_uri": {redirect}, "state": {state}}.Encode()
}
func request(req *http.Request, out any) error {
	resp, err := netClient.Do(req)
	if err != nil {
		return errors.New("Falha de rede ao consultar o Restream. Verifique sua conexão.")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		hint := "Veja o plano e as permissões da integração."
		switch resp.StatusCode {
		case 401:
			hint = "Refaça a autorização e confira as credenciais."
		case 403:
			hint = "Confira as permissões do aplicativo, da plataforma e do plano."
		case 429:
			hint = "Aguarde antes de tentar outra vez."
		case 400:
			hint = "Confira o endereço de retorno, os canais e o título."
		}
		return fmt.Errorf("Restream retornou %d. %s", resp.StatusCode, hint)
	}
	if out != nil && json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(out) != nil {
		return errors.New("O Restream devolveu uma resposta incompleta.")
	}
	return nil
}
func (l *Link) exchange(code string) error {
	v := url.Values{"grant_type": {"authorization_code"}, "redirect_uri": {redirect}, "code": {code}}
	if code == "" {
		if l.Access.Refresh == "" {
			return errors.New("Reconecte o Restream.")
		}
		v = url.Values{"grant_type": {"refresh_token"}, "refresh_token": {l.Access.Refresh}}
	}
	req, _ := http.NewRequest("POST", apiRoot+"/oauth/token", strings.NewReader(v.Encode()))
	req.SetBasicAuth(l.Client, l.Secret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var t Access
	if err := request(req, &t); err != nil {
		return err
	}
	if t.Token == "" || t.Seconds < 1 {
		return errors.New("Autorização incompleta. Confira o aplicativo no Restream.")
	}
	if t.Refresh == "" && code == "" {
		t.Refresh = l.Access.Refresh
	}
	t.Until = time.Now().Unix() + t.Seconds
	l.Access = t
	return nil
}
func (l Link) call(path string, out any) error {
	req, _ := http.NewRequest("GET", apiRoot+"/v2/"+path, nil)
	if path != "platform/all" {
		req.Header.Set("Authorization", "Bearer "+l.Access.Token)
	}
	return request(req, out)
}
func (l Link) channels() ([]Channel, error) {
	var v struct {
		Channels []Account `json:"channels"`
	}
	if err := l.call("user/channels", &v); err != nil {
		return nil, err
	}
	var providers []struct {
		ID   int
		Name string
	}
	if err := l.call("platform/all", &providers); err != nil {
		return nil, err
	}
	var a []Channel
	seen := map[int64]bool{}
	for _, c := range v.Channels {
		if c.ID <= 0 || seen[c.ID] {
			continue
		}
		seen[c.ID] = true
		platform := ""
		for _, p := range providers {
			if p.ID == c.Platform {
				platform = canonical(p.Name)
				break
			}
		}
		if platform == "" {
			continue
		}
		name := strings.TrimSpace(c.Name)
		if name == "" {
			name = platform + " " + strconv.FormatInt(c.ID, 10)
		}
		a = append(a, Channel{ID: fmt.Sprintf("r%d", c.ID), Remote: c.ID, Platform: platform, Label: name})
	}
	return a, nil
}

// The event-write API does not cover all four providers. Select an existing,
// unscheduled encoder draft, then verify it again immediately before the upload.
type Draft struct {
	ID, Title, Status string
	ScheduledFor      json.RawMessage
	IsRecordOnly      bool
	Destinations      []struct {
		ChannelID            int64
		StreamingOrientation string
	}
}

func (d Draft) matches(channels []Channel) bool {
	at := string(d.ScheduledFor)
	if at != "" && at != "null" && at != "0" && at != "\"\"" {
		return false
	}
	if d.Status != "upcoming" && d.Status != "draft" {
		return false
	}
	if !validEvent.MatchString(d.ID) || d.IsRecordOnly || len(channels) == 0 || len(channels) != len(d.Destinations) {
		return false
	}
	ids := map[int64]bool{}
	for _, c := range channels {
		if c.Remote <= 0 || ids[c.Remote] {
			return false
		}
		ids[c.Remote] = true
	}
	for _, dest := range d.Destinations {
		if !ids[dest.ChannelID] || dest.StreamingOrientation == "dual" {
			return false
		}
		delete(ids, dest.ChannelID)
	}
	return len(ids) == 0
}
func (l Link) findDraft(channels []Channel, filter string) (Draft, error) {
	var drafts []Draft
	if e := l.call("user/events/upcoming?source=2&scheduled=false", &drafts); e != nil {
		return Draft{}, e
	}
	var chosen Draft
	for _, d := range drafts {
		if d.matches(channels) && (filter == "" || strings.EqualFold(strings.TrimSpace(d.Title), filter)) {
			if chosen.ID != "" {
				return Draft{}, errors.New("Há mais de um rascunho compatível. Nos ajustes, informe o título exato de um deles.")
			}
			chosen = d
		}
	}
	if chosen.ID == "" {
		return Draft{}, errors.New("Nenhum rascunho compatível. No Restream, salve um Encoder RTMP sem agendamento com exatamente os canais marcados via Restream. Confira o filtro de título nos ajustes.")
	}
	return chosen, nil
}
func (l Link) prepare(channels []Channel, draft Draft) (Target, error) {
	if !draft.matches(channels) {
		return Target{}, errors.New("Revise a seleção novamente.")
	}
	path := "user/events/" + draft.ID
	var v Draft
	if err := l.call(path, &v); err != nil {
		return Target{}, err
	}
	if v.ID != draft.ID || v.Title != draft.Title || !v.matches(channels) {
		return Target{}, errors.New("O rascunho mudou. Envio bloqueado.")
	}
	var k struct{ StreamKey string }
	if err := l.call(path+"/streamKey", &k); err != nil {
		return Target{}, err
	}
	if !validKey(k.StreamKey) || !restreamServer(l.Server) {
		return Target{}, errors.New("Confira o servidor RTMPS do Restream.")
	}
	return Target{l.Server, k.StreamKey}, nil
}
