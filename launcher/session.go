package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// A second invocation asks the running instance to open the user's browser.
// No credential or caller-supplied destination passes through the data folder.
func requestPanel(data string) error {
	f, err := os.OpenFile(filepath.Join(data, "open-panel.request"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return f.Close()
}

func watchPanelRequests(ctx context.Context, data string, open func()) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if os.Remove(filepath.Join(data, "open-panel.request")) == nil {
				open()
			}
		}
	}
}

func (a *App) newPanelLink(base string) (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	key := hex.EncodeToString(raw[:])
	now := time.Now()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.panelTickets == nil {
		a.panelTickets = make(map[string]time.Time)
	}
	var oldest string
	for ticket, expires := range a.panelTickets {
		if !expires.After(now) {
			delete(a.panelTickets, ticket)
			continue
		}
		if oldest == "" || expires.Before(a.panelTickets[oldest]) {
			oldest = ticket
		}
	}
	if len(a.panelTickets) >= 8 {
		delete(a.panelTickets, oldest)
	}
	a.panelTickets[key] = now.Add(2 * time.Minute)
	return base + "#open=" + key, nil
}

func (a *App) exchangePanelLink(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Método inválido", 405)
		return
	}
	if r.Header.Get("Origin") != "http://"+a.host {
		http.Error(w, "Origem inválida", 403)
		return
	}
	key := r.Header.Get("X-Panel-Ticket")
	a.mu.Lock()
	expires := a.panelTickets[key]
	delete(a.panelTickets, key)
	a.mu.Unlock()
	if !expires.After(time.Now()) {
		http.Error(w, "Abra o painel pelo launcher.", 401)
		return
	}
	sendJSON(w, map[string]string{"token": a.token})
}
