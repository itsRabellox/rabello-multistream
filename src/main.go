// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"runtime"
	"slices"
	"strings"
	"time"
)

//go:embed web/*
var assets embed.FS

type Request struct {
	Choice                                                                  int
	Op, Pin, ID, Platform, Label, Server, Key, Title, Client, Secret, Nonce string
	On                                                                      bool
	Rate, Codec                                                             int
}
type row struct {
	Missing                   bool
	ID, Platform, Label, Type string
	On                        bool
	Status                    int
	Cleartext                 bool
}
type view struct {
	Updates                                                           updateView
	Login                                                             *loginView
	Rows                                                              []row
	Title, Notice                                                     string
	Linked, Configured, Online, Active, Stopping, External, Simulator bool
	Rate, Codec, Mask, Primary                                        int
	Since                                                             int64
}

func (a *App) view() view {
	v, r, s := a.vault, a.last, a.active
	x := view{Updates: a.updateView(), Login: a.loginView(), Title: v.Title, Notice: a.notice, Linked: v.Linked.Access.Token != "", Configured: v.Linked.Client != "", Online: a.fresh(), Active: s != nil || r.mode != 0, External: r.host == 6, Stopping: r.mode == 2, Rate: v.Rate, Codec: v.Codec, Mask: r.mask, Primary: r.primary, Simulator: a.simulator, Rows: []row{}}
	if s != nil {
		x.Since = s.since.Unix()
		x.Stopping = x.Stopping || s.stopped
	}
	if r.primary > 0 {
		state := 0
		if s != nil && s.main > 0 {
			state = 1
			if s.seq == r.seq {
				state = r.host
			}
		}
		x.Rows = append(x.Rows, row{false, "obs", platforms[r.primary], "Perfil do OBS", "obs", v.Primary == r.primary, state, false})
	}
	for _, c := range v.Channels {
		state := 0
		kind := "key"
		if c.Imported {
			kind = "login"
		}
		if c.Remote != 0 {
			kind = "cloud"
		}
		if s != nil {
			if i, ok := s.targets[c.ID]; ok {
				state = 1
				if s.seq == r.seq {
					if i < len(r.states) {
						state = r.states[i]
					} else {
						state = 4
					}
				}
			}
		}
		x.Rows = append(x.Rows, row{c.Imported && c.Key == "", c.ID, c.Platform, c.Label, kind, c.On, state, strings.HasPrefix(c.Server, "rtmp://")})
	}
	return x
}
func (a *App) act(q Request) (any, error) {
	v := a.vault
	v.Channels = slices.Clone(v.Channels)
	if q.Op == "view" {
		return a.view(), nil
	}
	if q.Op == "stop" {
		if a.active == nil && a.last.mode == 0 {
			return nil, errors.New("Sem live do Rabello.")
		}
		if a.active != nil {
			a.active.stopped = true
		}
		fmt.Fprintln(a.pipe, "STOP")
		return a.view(), nil
	}
	if a.active != nil || a.last.mode != 0 {
		return nil, errors.New("Encerre as saídas para alterar os canais.")
	}
	if q.Op == "start" {
		if q.Nonce == "" || q.Nonce != a.nonce || time.Since(a.reviewed) > 2*time.Minute {
			return nil, errors.New("Seleção alterada. Revise os destinos.")
		}
		a.nonce = ""
		p, e := a.plan()
		if e != nil {
			return nil, e
		}
		if e = a.start(p); e != nil {
			return nil, e
		}
		return a.view(), nil
	}
	a.nonce = ""
	a.notice = ""
	switch q.Op {
	case "github-token", "set-auto", "check-now", "disable-auto":
		return a.updateAction(q)
	case "platform-site", "platform-app":
		provider, ok := providers[q.Platform]
		if !ok {
			return nil, errors.New("Plataforma inválida.")
		}
		link := provider.dashboard
		if q.Op == "platform-app" {
			link = provider.app
		}
		if a.simulator {
			return a.view(), nil
		}
		return a.view(), openLink(link)
	case "platform-login":
		if e := a.beginImport(q); e != nil {
			return nil, e
		}
		return a.view(), nil
	case "cancel-login":
		if a.login != nil && a.login.id == q.ID {
			a.login = nil
		}
		return a.view(), nil
	case "import-login":
		if e := a.saveImport(q, v); e != nil {
			return nil, e
		}
		return a.view(), nil
	case "unpair":
		a.login = nil
		v.Session = random()
		a.state = ""
		a.pending = Link{}
		a.rotate()
	case "review":
		p, e := a.plan()
		if e != nil {
			return nil, e
		}
		a.draft = Draft{}
		if len(p.cloud) > 0 {
			if e = a.refresh(); e != nil {
				return nil, e
			}
			a.draft, e = a.vault.Linked.findDraft(p.cloud, a.vault.Title)
			if e != nil {
				return nil, e
			}
		}
		a.reviewed = time.Now()
		a.nonce = random()
		return map[string]any{"Draft": a.draft.Title, "Names": p.names, "Nonce": a.nonce, "Cloud": len(p.cloud), "Uploads": len(p.local) + btoi(len(p.cloud) > 0) + btoi(v.Primary != 0)}, nil
	case "toggle", "remove":
		if q.ID == "obs" && q.Op == "toggle" {
			if a.last.primary == 0 || q.Platform != platforms[a.last.primary] {
				return nil, errors.New("Confira o perfil do OBS.")
			}
			v.Primary = 0
			if q.On {
				v.Primary = a.last.primary
			}
		} else {
			idx := slices.IndexFunc(v.Channels, func(c Channel) bool { return c.ID == q.ID })
			if idx < 0 {
				return nil, errors.New("Canal não encontrado.")
			}
			if q.Op == "remove" {
				v.Channels = slices.Delete(v.Channels, idx, idx+1)
			} else {
				if q.On && v.Channels[idx].Imported && v.Channels[idx].Key == "" {
					return nil, errors.New("Adicione a URL e a chave desse canal antes de selecioná-lo.")
				}
				v.Channels[idx].On = q.On
			}
		}
		if q.Op == "toggle" && q.On {
			p := q.Platform
			if q.ID != "obs" {
				for _, c := range v.Channels {
					if c.ID == q.ID {
						p = c.Platform
					}
				}
			}
			if q.ID != "obs" && v.Primary > 0 && platforms[v.Primary] == p {
				v.Primary = 0
			}
			for i, c := range v.Channels {
				if c.ID != q.ID && c.Platform == p {
					v.Channels[i].On = false
				}
			}
		}
	case "key":
		if !slices.Contains(platforms[1:], q.Platform) || !validKey(q.Key) || !validServer(q.Server) || len(q.Label) > 110 {
			return nil, errors.New("Confira a plataforma, o servidor RTMP/RTMPS sem parâmetros e a chave.")
		}
		if q.ID != "" {
			idx := slices.IndexFunc(v.Channels, func(c Channel) bool { return c.ID == q.ID && c.Imported && c.Platform == q.Platform })
			if idx < 0 {
				return nil, errors.New("Confira a conta que deseja configurar.")
			}
			c := &v.Channels[idx]
			c.Server = q.Server
			c.Key = q.Key
			c.On = false
			a.notice = "Chave salva. Confira o canal antes de marcá-lo."
			break
		}
		label := strings.TrimSpace(q.Label)
		if label == "" {
			label = "Chave salva"
		}
		c := Channel{ID: "d" + random()[:14], Platform: q.Platform, Label: label, Server: q.Server, Key: q.Key}
		idx := slices.IndexFunc(v.Channels, func(c Channel) bool { return c.Platform == q.Platform && c.Remote == 0 && !c.Imported })
		if idx < 0 {
			v.Channels = append(v.Channels, c)
		} else {
			v.Channels[idx] = c
		}
		a.notice = "Chave salva. Marque o canal quando quiser transmitir."
	case "settings":
		if q.Rate < 600 || q.Rate > 16000 || q.Codec < 0 || q.Codec > 4 || len(q.Title) > 240 {
			return nil, errors.New("Confira o título e a taxa de vídeo.")
		}
		v.Rate = q.Rate
		v.Codec = q.Codec
		v.Title = strings.TrimSpace(q.Title)
		a.notice = "Ajustes salvos."
	case "apps", "channels", "guide":
		address := map[string]string{"apps": "https://developers.restream.io/apps", "channels": "https://app.restream.io/", "guide": "https://developers.restream.io/guide/getting-started"}[q.Op]
		return a.view(), openLink(address)
	case "auth":
		a.login = nil
		if q.Client == "" && q.Secret == "" {
			q.Client = v.Linked.Client
			q.Secret = v.Linked.Secret
		}
		if q.Server == "" {
			q.Server = v.Linked.Server
		}
		if q.Client == "" || q.Secret == "" || len(q.Client) > 250 || len(q.Secret) > 500 || !restreamServer(q.Server) {
			return nil, errors.New("Preencha ID, segredo e servidor RTMPS do Restream.")
		}
		a.pending = Link{Client: q.Client, Secret: q.Secret, Server: q.Server}
		a.state = random()
		a.expire = time.Now().Add(6 * time.Minute)
		if e := openLink(a.pending.authorize(a.state)); e != nil {
			return nil, e
		}
		a.notice = "Conclua a autorização no navegador e volte ao painel."
		return a.view(), nil
	case "sync":
		err := a.syncCloud()
		return a.view(), err
	case "logout":
		v.Linked = Link{}
		v.Channels = slices.DeleteFunc(v.Channels, func(c Channel) bool { return c.Remote != 0 })
		a.state = ""
		a.pending = Link{}
		a.notice = "Restream removido do perfil local."
	default:
		return nil, errors.New("Ação indisponível.")
	}
	if err := a.save(v); err != nil {
		return nil, err
	}
	return a.view(), nil
}
func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}
func (a *App) callback(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	q := r.URL.Query()
	if a.state == "" || a.state != q.Get("state") || time.Now().After(a.expire) || a.active != nil || a.last.mode != 0 {
		http.Error(w, "Autorização vencida ou painel ocupado. Recomece pelo OBS.", 403)
		return
	}
	a.state = ""
	a.nonce = ""
	l := a.pending
	a.pending = Link{}
	code := q.Get("code")
	if code == "" {
		a.notice = "Autorização cancelada."
		fmt.Fprint(w, a.notice)
		return
	}
	if err := l.exchange(code); err != nil {
		a.notice = err.Error()
		fmt.Fprint(w, a.notice)
		return
	}
	v := a.vault
	v.Linked = l
	v.Channels = slices.DeleteFunc(slices.Clone(v.Channels), func(c Channel) bool { return c.Remote != 0 })
	if e := a.save(v); e != nil {
		a.notice = e.Error()
		fmt.Fprint(w, a.notice)
		return
	}
	if e := a.syncCloud(); e != nil {
		a.notice = e.Error()
	}
	fmt.Fprint(w, "Restream autorizado. Volte ao painel Rabello dentro do OBS. ", a.notice)
}
func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'; object-src 'none'")
	if r.Method == "GET" && ((r.Host == "localhost:18376" && (r.URL.Path == "/login/kick" || r.URL.Path == "/login/twitch")) || (r.Host == host && (r.URL.Path == "/login/tiktok/" || (r.URL.Path == "/" && r.URL.Query().Has("state"))))) {
		a.importCallback(w, r)
		return
	}
	if r.Host != host {
		http.Error(w, "Host inválido", 403)
		return
	}
	if r.Method == "GET" {
		if r.URL.Path == "/retorno" {
			a.callback(w, r)
			return
		}
		path := r.URL.Path
		if path == "/" {
			path = "/index.html"
		}
		if mime, ok := map[string]string{"/index.html": "text/html", "/app.js": "text/javascript", "/style.css": "text/css"}[path]; ok {
			b, _ := assets.ReadFile("web" + path)
			h.Set("Content-Type", mime+"; charset=utf-8")
			w.Write(b)
			return
		}
		http.NotFound(w, r)
		return
	}
	if r.Method != "POST" || r.URL.Path != "/rpc" || r.Header.Get("Origin") != origin || r.Header.Get("Content-Type") != "application/json" {
		http.Error(w, "Acesso negado", 403)
		return
	}
	var q Request
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&q) != nil {
		http.Error(w, "Requisição inválida", 400)
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	h.Set("Content-Type", "application/json; charset=utf-8")
	write := func(v any) { json.NewEncoder(w).Encode(v) }
	if q.Op == "pair" {
		if len(a.pin) != 8 || time.Now().After(a.pairEnd) || a.tries >= 5 || subtle.ConstantTimeCompare([]byte(q.Pin), []byte(a.pin)) != 1 {
			a.tries++
			write(map[string]string{"Error": "Código inválido ou vencido. Abra Parear painel no OBS."})
			return
		}
		v := a.vault
		v.Session = random()
		a.login = nil
		if err := a.save(v); err != nil {
			write(map[string]string{"Error": err.Error()})
			return
		}
		a.nonce = ""
		a.rotate()
		write(map[string]string{"Session": a.vault.Session})
		return
	}
	auth := r.Header.Get("Authorization")
	if len(a.vault.Session) < 64 || subtle.ConstantTimeCompare([]byte(auth), []byte("Bearer "+a.vault.Session)) != 1 {
		w.WriteHeader(401)
		write(map[string]string{"Error": "Pareie o painel."})
		return
	}
	res, e := a.act(q)
	if e != nil {
		write(map[string]string{"Error": e.Error()})
		return
	}
	write(res)
}
func main() {
	if runtime.GOOS != "windows" {
		return
	}
	if len(os.Args) > 1 {
		if os.Args[1] == "--aplicar-atualizacao" {
			runWorker(os.Args[2:])
		}
		return
	}
	a := &App{pipe: os.Stdout}
	if a.load() != nil {
		fmt.Println("PIN -2")
		return
	}
	ln, e := net.Listen("tcp4", host)
	if e != nil {
		fmt.Println("PIN -1")
		return
	}
	a.rotate()
	parent := os.Getppid()
	a.beginUpdates()
	go func() { a.read(os.Stdin); a.exitUpdates(parent); os.Exit(0) }()
	server := &http.Server{Handler: a, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, IdleTimeout: 35 * time.Second, MaxHeaderBytes: 16384, ErrorLog: log.New(io.Discard, "", 0)}
	server.Serve(ln)
}
