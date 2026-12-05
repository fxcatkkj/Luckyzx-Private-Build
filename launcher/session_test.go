package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestOpenPanelTicketLifecycle(t *testing.T) {
	a := &App{host: "127.0.0.1:4321", token: strings.Repeat("a", 64)}
	base := "http://" + a.host + "/"
	newTicket := func() string {
		link, err := a.newPanelLink(base)
		if err != nil || !strings.HasPrefix(link, base+"#open=") || strings.Contains(link, a.token) {
			t.Fatal("invalid launch link")
		}
		return strings.TrimPrefix(link, base+"#open=")
	}
	exchange := func(key, origin string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, base+"api/open-panel", nil)
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Panel-Ticket", key)
		w := httptest.NewRecorder()
		a.handler().ServeHTTP(w, r)
		return w
	}
	ticket := newTicket()
	if exchange(ticket, "").Code != 403 {
		t.Fatal("missing origin accepted")
	}
	w := exchange(ticket, "http://"+a.host)
	var body struct{ Token string }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &body) != nil || body.Token != a.token {
		t.Fatal("valid link failed")
	}
	if exchange(ticket, "http://"+a.host).Code != 401 {
		t.Fatal("ticket reused")
	}
	expired := newTicket()
	a.panelTickets[expired] = time.Now().Add(-time.Second)
	if exchange(expired, "http://"+a.host).Code != 401 {
		t.Fatal("expired ticket accepted")
	}
	for i := 0; i < 16; i++ {
		newTicket()
	}
	if len(a.panelTickets) > 8 {
		t.Fatal("pending ticket limit exceeded")
	}
	metadata, _ := json.Marshal(serviceInfo{Version: Version})
	if string(metadata) != "{\"version\":\""+Version+"\"}" {
		t.Fatal("unexpected session data on disk")
	}
}
