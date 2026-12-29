package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"github.com/goccy/go-yaml"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func testAPI(t *testing.T) (*App, func(string, any, int, string) *httptest.ResponseRecorder) {
	t.Helper()
	a := newApp(t.TempDir(), "panel.example.org", true)
	a.engine = &fakeAgent{}
	db, _ := a.db.DB()
	t.Cleanup(func() { db.Close() })
	h := a.router()
	return a, func(path string, v any, status int, ua string) *httptest.ResponseRecorder {
		t.Helper()
		method := http.MethodGet
		if v != nil {
			method = http.MethodPost
		}
		b, _ := json.Marshal(v)
		r := httptest.NewRequest(method, path, bytes.NewReader(b))
		r.Header.Set("X-Vgate", "1")
		r.Header.Set("User-Agent", ua)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("expected %d got %d", status, w.Code)
		}
		return w
	}
}
func TestSubscriptions(t *testing.T) {
	a, call := testAPI(t)
	for _, id := range []string{"wireguard", "vless", "vmess", "trojan"} {
		call("/api/accounts/create", Account{Protocol: id, Name: "sub-user"}, 200, "")
	}
	sub := Subscription{Name: "Mobile", Accounts: []uint{1}}
	post := func(op string, status int) string {
		return call("/api/subscriptions/"+op, sub, status, "").Body.String()
	}
	post("create", 409)
	sub.Accounts = []uint{2, 2}
	post("create", 409)
	sub.Accounts = []uint{2, 3, 4}
	post("create", 200)
	sub.ID = 1
	link := func() string {
		var v struct{ Path string }
		if json.Unmarshal([]byte(post("link", 200)), &v) != nil || !strings.HasPrefix(v.Path, "/sub/") {
			t.Fatal("bad link")
		}
		return v.Path
	}
	path := link()
	if strings.Contains(call("/api/overview", nil, 200, "").Body.String(), path[5:]) {
		t.Fatal("token leak")
	}
	var clash struct {
		Proxies []node `yaml:"proxies"`
	}
	if yaml.Unmarshal(call(path, nil, 200, "Mihomo").Body.Bytes(), &clash) != nil || len(clash.Proxies) != 3 {
		t.Fatal("clash")
	}
	var box struct{ Outbounds []node }
	if json.Unmarshal(call(path, nil, 200, "sing-box").Body.Bytes(), &box) != nil || len(box.Outbounds) != 4 {
		t.Fatal("sing-box")
	}
	raw, e := base64.StdEncoding.DecodeString(call(path, nil, 200, "").Body.String())
	if e != nil || !bytes.Equal(raw, call(path+"?format=uri", nil, 200, "").Body.Bytes()) {
		t.Fatal("base64")
	}
	call(path+"?format=bad", nil, 400, "")
	post("reset", 200)
	call(path, nil, 404, "")
	path = link()
	post("toggle", 200)
	call(path, nil, 404, "")
	post("toggle", 200)
	call(path, nil, 200, "")
	sub.Expires = time.Now().Unix() - 1
	post("edit", 200)
	call(path, nil, 404, "")
	sub.Expires = 0
	post("edit", 200)
	a.db.Delete(&Account{}, 2)
	a.db.Model(&Account{}).Where("id=3").Update("enabled", false)
	a.db.Model(&Account{}).Where("id=4").Update("expires", 1)
	call(path, nil, 404, "")
	post("delete", 200)
	post("link", 409)
}

func TestAllSubscriptionNodes(t *testing.T) {
	_, call := testAPI(t)
	s := Subscription{Name: "All public nodes"}
	for _, p := range catalog {
		if !subscribable(p.ID) {
			continue
		}
		call("/api/accounts/create", Account{Protocol: p.ID, Name: "shared-name"}, 200, "")
		s.Accounts = append(s.Accounts, uint(len(s.Accounts)+1))
	}
	call("/api/subscriptions/create", s, 200, "")
	var result struct{ Path string }
	if json.Unmarshal(call("/api/subscriptions/link", Subscription{ID: 1}, 200, "").Body.Bytes(), &result) != nil {
		t.Fatal("link")
	}
	var doc struct {
		Proxies []node `yaml:"proxies"`
	}
	if yaml.Unmarshal(call(result.Path, nil, 200, "Clash").Body.Bytes(), &doc) != nil || len(doc.Proxies) != 9 {
		t.Fatal("expected nine nodes")
	}
	var box struct{ Outbounds []node }
	if json.Unmarshal(call(result.Path, nil, 200, "sing-box").Body.Bytes(), &box) != nil || len(box.Outbounds) != 10 {
		t.Fatal("selector or node missing")
	}
	unique := map[string]bool{}
	for i, p := range doc.Proxies {
		name := p["name"].(string)
		if unique[name] || name != box.Outbounds[i+1]["tag"] {
			t.Fatal("conflicting labels")
		}
		unique[name] = true
		if p["type"] == "http" && (p["username"] != "shared-name" || p["tls"] != true) {
			t.Fatal("HTTPS identity")
		}
	}
}
