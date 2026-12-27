// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const cadence = 5 * time.Minute

type updaterState struct {
	busy, closing bool
	cancel        context.CancelFunc
	serial        int
	msg, warning  string
	ready         pendingUpdate
	stage         sync.Mutex
}
type updateView struct {
	Current, Ready, Message, Warning string
	Enabled, Busy                    bool
}

func (a *App) updateView() updateView {
	u := &a.updater
	return updateView{version, u.ready.Version, u.msg, u.warning, a.vault.GitHubToken != "", u.busy}
}

// All state changes run under the app lock. Network and archive work never
// hold that lock: OBS reports and the stop button have to remain responsive.
func (a *App) updateAction(q Request) (any, error) {
	u := &a.updater
	if u.closing {
		return nil, errInstall
	}
	switch q.Op {
	case "github-token":
		if !a.simulator {
			return a.view(), openLink(tokenPage)
		}
	case "set-auto", "disable-auto":
		v := a.vault
		v.GitHubToken = ""
		if q.Op == "set-auto" {
			t := strings.TrimSpace(q.Secret)
			if !strings.HasPrefix(t, "github_pat_") || len(t) < 24 || len(t) > 512 || strings.ContainsAny(t, " \r\n\t\x00") {
				return nil, errors.New("Use um token fine-grained do GitHub com acesso de leitura ao Rabello.")
			}
			v.GitHubToken = t
		}
		if err := a.save(v); err != nil {
			return nil, err
		}
		if u.cancel != nil {
			u.cancel()
		}
		u.serial++
		u.busy = false
		u.ready = pendingUpdate{}
		u.msg, u.warning = "", ""
		if q.Op == "disable-auto" {
			if !a.simulator {
				u.stage.Lock()
				if dir := cacheDir(); dir != "" {
					os.Remove(filepath.Join(dir, readyFile))
				}
				u.stage.Unlock()
			}
		} else {
			a.checkUpdates()
		}
	case "check-now":
		if a.vault.GitHubToken == "" {
			return nil, errors.New("Ative as atualizações primeiro.")
		}
		a.checkUpdates()
	}
	return a.view(), nil
}
func (a *App) checkUpdates() {
	u := &a.updater
	token := a.vault.GitHubToken
	if u.busy || u.closing || token == "" {
		return
	}
	if a.simulator {
		u.msg = "Simulação concluída. Nenhum acesso ao GitHub."
		return
	}
	base := version
	if u.ready.Version != "" {
		base = u.ready.Version
	}
	u.busy = true
	u.msg = "Consultando o GitHub…"
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	u.cancel = cancel
	u.serial++
	serial := u.serial
	go func() {
		defer cancel()
		client := updateClient()
		v, entry, err := latest(ctx, client, token, base)
		var staged pendingUpdate
		if err == nil && v != base {
			a.mu.Lock()
			if u.serial != serial || u.closing {
				a.mu.Unlock()
				return
			}
			u.msg = "Baixando a versão " + v + "…"
			a.mu.Unlock()
			var archive []byte
			archive, err = download(ctx, client, token, entry)
			if err == nil {
				_, err = unpack(archive, v)
			}
			if err == nil {
				u.stage.Lock()
				if ctx.Err() == nil {
					staged, err = prepareWorker(archive, v)
				} else {
					err = errNetwork
				}
				u.stage.Unlock()
			}
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		if u.serial != serial || u.closing {
			return
		}
		u.busy = false
		if err != nil {
			u.warning = err.Error()
			u.msg = ""
			return
		}
		if staged.Version != "" {
			u.ready = staged
		}
		u.warning = ""
		u.msg = "Você já tem a versão mais recente."
		if u.ready.Version != "" {
			u.msg = "Versão " + u.ready.Version + " pronta. Será instalada ao fechar o OBS."
		}
	}()
}

func (a *App) beginUpdates() {
	if dir := cacheDir(); dir != "" {
		path := filepath.Join(dir, statusFile)
		if status, e := localFile(path, 128); e == nil {
			switch string(status) {
			case "ok-" + version:
				a.notice = "Rabello atualizado para " + version + "."
			case "aberto":
				a.notice = "O OBS ainda estava aberto. A atualização será tentada novamente."
			case "permissao":
				a.notice = "Falha ao aplicar a atualização. Confira as permissões da pasta do plugin."
			case "pacote":
				a.notice = "O pacote de atualização foi recusado. A instalação foi mantida."
			case "restauracao":
				a.notice = "Restauração incompleta. Reinstale a versão do GitHub com o OBS fechado."
			}
			os.Remove(path)
		}
	}
	a.checkUpdates()
	go func() {
		ticker := time.NewTicker(cadence)
		defer ticker.Stop()
		for range ticker.C {
			a.mu.Lock()
			a.checkUpdates()
			closing := a.updater.closing
			a.mu.Unlock()
			if closing {
				return
			}
		}
	}()
}

func (a *App) exitUpdates(parent int) {
	a.mu.Lock()
	u := &a.updater
	u.closing = true
	if u.cancel != nil {
		u.cancel()
	}
	staged := u.ready
	a.mu.Unlock()
	if staged.Version != "" && startWorker(staged, parent) != nil {
		storeStatus("permissao")
	}
}
