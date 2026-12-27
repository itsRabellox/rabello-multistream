// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const host = "127.0.0.1:18376"
const origin = "http://" + host
const maxLocal = 6

var platforms = []string{"", "Twitch", "YouTube", "Kick", "TikTok"}

func canonical(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	for _, p := range platforms[1:] {
		if name == strings.ToLower(p) || strings.HasPrefix(name, strings.ToLower(p)+" ") {
			return p
		}
	}
	return ""
}
func random() string {
	var b [32]byte
	if _, e := rand.Read(b[:]); e != nil {
		panic("Sistema sem aleatoriedade")
	}
	return hex.EncodeToString(b[:])
}
func validKey(s string) bool {
	return len(s) > 0 && len(s) <= 2048 && !strings.ContainsAny(s, " \n\r\t\x00")
}
func validServer(s string) bool {
	u, err := url.Parse(s)
	return err == nil && len(s) < 600 && u.Hostname() != "" && u.User == nil && u.Fragment == "" && u.RawQuery == "" && !strings.ContainsAny(s, " \t\r\n\x00") && (strings.HasPrefix(s, "rtmps://") || strings.HasPrefix(s, "rtmp://"))
}
func restreamServer(s string) bool {
	if !validServer(s) {
		return false
	}
	u, _ := url.Parse(s)
	return u.Scheme == "rtmps" && strings.HasSuffix(strings.ToLower(u.Hostname()), ".restream.io") && (u.Port() == "" || u.Port() == "443")
}

type Channel struct {
	Imported            bool
	ID, Platform, Label string
	Remote              int64
	Server, Key         string
	On                  bool
}
type Target struct{ Server, Key string }
type Vault struct {
	GitHubToken string
	Session     string
	Rate, Codec int
	Linked      Link
	Channels    []Channel
	Primary     int
	Title       string
}
type Report struct {
	seq, mode, primary, mask, host int
	states                         []int
	at                             time.Time
}
type Session struct {
	seq, main int
	targets   map[string]int
	since     time.Time
	stopped   bool
	stamp     string
}
type App struct {
	updater                           updaterState
	login                             *importFlow
	mu                                sync.Mutex
	folder, pin, nonce, notice, state string
	draft                             Draft
	reviewed                          time.Time
	pairEnd, expire                   time.Time
	pending                           Link
	tries                             int
	vault                             Vault
	last                              Report
	active                            *Session
	pipe                              io.Writer
	simulator                         bool
}

func (a *App) save(v Vault) error {
	if !a.simulator {
		raw, err := json.Marshal(v)
		if err != nil {
			return err
		}
		defer clear(raw)
		b, err := protect(raw, true)
		if err != nil {
			return err
		}
		file := filepath.Join(a.folder, "perfil.dat")
		tmp, err := os.CreateTemp(a.folder, ".salvar-")
		if err != nil {
			return errors.New("Não foi possível salvar o perfil.")
		}
		name := tmp.Name()
		defer os.Remove(name)
		_, err = tmp.Write(b)
		cerr := tmp.Close()
		if err != nil || cerr != nil || os.Rename(name, file) != nil {
			return errors.New("Não foi possível atualizar o perfil.")
		}
	}
	a.vault = v
	return nil
}
func (a *App) load() error {
	dir, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	a.folder = filepath.Join(dir, "RabelloMultistream")
	if err = os.MkdirAll(a.folder, 0700); err != nil {
		return err
	}
	b, err := os.ReadFile(filepath.Join(a.folder, "perfil.dat"))
	if os.IsNotExist(err) {
		return a.save(Vault{Session: random(), Rate: 4500})
	}
	if err != nil {
		return err
	}
	p, err := protect(b, false)
	if err != nil {
		return err
	}
	defer clear(p)
	if json.Unmarshal(p, &a.vault) != nil || len(a.vault.Session) != 64 {
		return errors.New("Perfil ilegível.")
	}
	return nil
}
func (a *App) rotate() {
	n, _ := rand.Int(rand.Reader, big.NewInt(90000000))
	a.pin = fmt.Sprint(n.Int64() + 10000000)
	a.tries = 0
	a.pairEnd = time.Time{}
	fmt.Fprintln(a.pipe, "PIN", a.pin)
}
func (a *App) read(r io.Reader) {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		a.input(sc.Text())
	}
}
func (a *App) input(s string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if s == "PROFILE" {
		a.login = nil
		a.nonce = ""
		a.vault.Primary = 0
		for i := range a.vault.Channels {
			a.vault.Channels[i].On = false
		}
		a.notice = "O perfil mudou. Confira a conexão principal do OBS e escolha os destinos de novo."
		return
	}
	if s == "PAIR" {
		a.pairEnd = time.Now().Add(3 * time.Minute)
		a.tries = 0
		return
	}
	if !strings.HasPrefix(s, "STATE ") {
		return
	}
	f := strings.Fields(s)[1:]
	if len(f) < 6 {
		return
	}
	nums := make([]int, len(f))
	for i, v := range f {
		n, e := strconv.Atoi(v)
		if e != nil || n < 0 {
			return
		}
		nums[i] = n
	}
	if nums[2] > 2 || nums[5] != len(f)-6 {
		return
	}
	if a.vault.Primary != 0 && a.vault.Primary != nums[2] && a.active == nil {
		a.vault.Primary = 0
		a.nonce = ""
	}
	a.last = Report{nums[0], nums[1], nums[2], nums[3], nums[4], nums[6:], time.Now()}
	if a.active != nil && a.last.mode == 0 && (a.last.seq == a.active.seq || time.Since(a.active.since) > 10*time.Second) {
		a.active = nil
	}
}
func (a *App) fresh() bool { return time.Since(a.last.at) < 5*time.Second }
func (a *App) refresh() error {
	l := a.vault.Linked
	if l.Access.Token == "" {
		return errors.New("Conecte o Restream primeiro.")
	}
	if l.Access.Until < time.Now().Unix()+150 {
		if e := l.exchange(""); e != nil {
			return e
		}
		v := a.vault
		v.Linked = l
		if e := a.save(v); e != nil {
			return e
		}
	}
	return nil
}
func (a *App) syncCloud() error {
	if err := a.refresh(); err != nil {
		return err
	}
	linked, err := a.vault.Linked.channels()
	if err != nil {
		return err
	}
	v := a.vault
	v.Channels = nil
	for _, c := range a.vault.Channels {
		if c.Remote == 0 {
			v.Channels = append(v.Channels, c)
		} else {
			for j, r := range linked {
				if c.ID == r.ID && c.Platform == r.Platform && c.Label == r.Label {
					linked[j].On = c.On
				}
			}
		}
	}
	v.Channels = append(v.Channels, linked...)
	if len(linked) == 0 {
		a.notice = "Vincule os canais no Restream e use Sincronizar."
	} else {
		a.notice = "Contas sincronizadas. Confira os destinos."
	}
	return a.save(v)
}

type Plan struct {
	local   []Target
	cloud   []Channel
	session Session
	names   []string
}

func (a *App) plan() (Plan, error) {
	v := a.vault
	p := Plan{session: Session{targets: map[string]int{}}}
	if !a.fresh() {
		return p, errors.New("Sem comunicação com o OBS. Reabra o OBS.")
	}
	if a.last.mode != 0 || a.active != nil || a.last.host == 6 {
		return p, errors.New("Já existe uma transmissão. Encerre a atual primeiro.")
	}
	seen := map[string]bool{}
	if v.Primary != 0 {
		if v.Primary != a.last.primary {
			return p, errors.New("A conta principal mudou. Confira o perfil e marque novamente.")
		}
		p.session.main = v.Primary
		p.names = append(p.names, platforms[v.Primary]+" · perfil do OBS")
		seen[platforms[v.Primary]] = true
	}
	for _, c := range v.Channels {
		if c.On {
			if seen[c.Platform] {
				return p, fmt.Errorf("Selecione apenas uma conexão para %s.", c.Platform)
			}
			seen[c.Platform] = true
			if c.Remote != 0 {
				p.cloud = append(p.cloud, c)
			} else {
				if !validServer(c.Server) || !validKey(c.Key) {
					return p, errors.New("Dados de envio inválidos.")
				}
				p.session.targets[c.ID] = len(p.local)
				p.local = append(p.local, Target{c.Server, c.Key})
			}
			p.names = append(p.names, c.Platform+" · "+c.Label)
		}
	}
	if len(p.names) == 0 {
		return p, errors.New("Marque pelo menos um canal.")
	}
	if len(p.local)+len(p.cloud) > 0 && (v.Codec < 0 || v.Codec > 4 || a.last.mask&(1<<v.Codec) == 0 || v.Rate < 600 || v.Rate > 16000) {
		return p, errors.New("Escolha um codificador disponível nos ajustes.")
	}
	return p, nil
}
func (a *App) start(p Plan) error {
	if len(p.cloud) > 0 {
		if e := a.refresh(); e != nil {
			return e
		}
		available, e := a.vault.Linked.channels()
		if e != nil {
			return e
		}
		for _, ch := range p.cloud {
			found := false
			for _, r := range available {
				if ch.Remote == r.Remote && ch.Platform == r.Platform && ch.Label == r.Label {
					found = true
				}
			}
			if !found {
				return errors.New("Um canal mudou. Sincronize e revise os destinos.")
			}
		}
		target, e := a.vault.Linked.prepare(p.cloud, a.draft)
		if e != nil {
			return e
		}
		for _, ch := range p.cloud {
			p.session.targets[ch.ID] = len(p.local)
		}
		p.local = append(p.local, target)
	}
	if len(p.local) > maxLocal {
		return errors.New("Muitos destinos ativos.")
	}
	seq := a.last.seq + 1
	if seq >= 100000000 {
		seq = 1
	}
	var b strings.Builder
	fmt.Fprintf(&b, "START %d %d %d %d %d", seq, p.session.main, len(p.local), a.vault.Rate, a.vault.Codec)
	for _, t := range p.local {
		fmt.Fprintf(&b, " %x %x", t.Server, t.Key)
	}
	if _, e := fmt.Fprintln(a.pipe, b.String()); e != nil {
		return errors.New("Falha na comunicação com o plugin.")
	}
	p.session.seq = seq
	p.session.since = time.Now()
	a.login = nil
	a.active = &p.session
	a.notice = ""
	return nil
}
