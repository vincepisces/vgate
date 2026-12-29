package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestDrivers(t *testing.T) {
	for _, p := range catalog {
		t.Run(p.ID, func(t *testing.T) {
			a := Account{Name: "office-01", Protocol: p.ID, Slot: 2, Enabled: true}
			s := p.Engine.Issue()
			peer := p.Engine.Entry(a, s)
			server, controller := sing("ss2022").Issue(), token(24)
			line, err := renderKeys(p, []Peer{peer}, server, controller)
			content := p.Engine.Export(a, s, "panel.example.org", Runtime{Public: server, TLSCrypt: demoTLSCrypt()}).Content
			if err != nil || line == "" || !strings.Contains(profileText(t, p.ID, content), map[bool]string{true: "127.0.0.1", false: "panel.example.org"}[sing(p.ID).local()]) {
				t.Fatal("invalid configuration")
			}
			if (p.ID == "wireguard" || p.ID == "openvpn") && strings.Contains(line, s) {
				t.Fatal("client secret in server configuration")
			}
			invalid := peer
			invalid.Name = "line\nbreak"
			bad := peer
			bad.Key += "\n"
			for _, v := range [][]Peer{{invalid}, {bad}, {peer, peer}} {
				if _, err := renderKeys(p, v, server, controller); err == nil {
					t.Fatal("accepted malformed peer set")
				}
			}
		})
	}
	if handle(Request{ID: "../unknown", Action: "status"}).Error == "" {
		t.Fatal("accepted unknown protocol")
	}
}

type fakeAgent struct {
	fail  bool
	peers []Peer
}

func (f *fakeAgent) Call(q Request) Runtime {
	if q.Action == "profile" && q.ID == "openvpn" {
		if f.fail {
			return Runtime{Error: "profile failed"}
		}
		return Runtime{Public: "demo", TLSCrypt: demoTLSCrypt()}
	}
	if q.Action == "issue" && q.ID == "openvpn" {
		return Runtime{Client: clientPEM(random(32), random(32))}
	}
	if q.Action == "sync" {
		if f.fail {
			return Runtime{Error: "sync failed"}
		}
		f.peers = q.Peers
	}
	return Runtime{State: "running", Public: "AAAAAAAAAAAAAAAAAAAAAA==", TLSCrypt: "never-expose", Client: "never-expose"}
}

func TestPanel(t *testing.T) {
	gin.SetMode(gin.ReleaseMode)
	dir := t.TempDir()
	a := newApp(dir, "panel.example.org", false)
	db, _ := a.db.DB()
	defer db.Close()
	f := &fakeAgent{}
	a.engine = f
	h := a.router()
	var sess *http.Cookie
	origin := "https://panel.example.org"
	call := func(path string, v any, status int) *httptest.ResponseRecorder {
		t.Helper()
		b, _ := json.Marshal(v)
		method := "POST"
		if v == nil {
			method = "GET"
		}
		r := httptest.NewRequest(method, "/api/"+path, bytes.NewReader(b))
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Vgate", "1")
		if sess != nil {
			r.AddCookie(sess)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s: expected %d, got %d", path, status, w.Code)
		}
		return w
	}
	call("overview", nil, 401)
	login := map[string]string{"Name": "admin", "Password": read(dir + "/initial-password")}
	origin = "https://invalid.example.org"
	call("login", login, 403)
	origin = "https://panel.example.org"
	sess = call("login", login, 200).Result().Cookies()[0]
	if !sess.Secure || !sess.HttpOnly || sess.SameSite != http.SameSiteStrictMode {
		t.Fatal("unsafe session cookie")
	}
	call("service/unknown/install", true, 400)
	for _, p := range catalog {
		v := Account{Name: "test-user", Protocol: p.ID}
		f.fail = true
		call("accounts/create", v, 409)
		f.fail = false
		call("accounts/create", v, 200)
		if len(f.peers) != 1 {
			t.Fatal("account not provisioned")
		}
		var x Account
		if err := a.db.Where("protocol = ?", p.ID).First(&x).Error; err != nil {
			t.Fatal(err)
		}
		s, e := a.secret(x)
		if e != nil || s == "" || bytes.Contains(x.Secret, []byte(s)) {
			t.Fatal("credential storage")
		}
		overview := call("overview", nil, 200).Body.String()
		if strings.Contains(overview, s) || strings.Contains(overview, "never-expose") {
			t.Fatal("credential exposed in overview")
		}
		call("service/"+p.ID+"/remove", true, 409)
		call("accounts/create", v, 409)
		out := call("accounts/export", x, 200).Body.String()
		var exported Credential
		if json.Unmarshal([]byte(out), &exported) != nil || (p.ID != "openvpn" && !strings.Contains(profileText(t, p.ID, exported.Content), s)) {
			t.Fatal("credential missing")
		}
		call("accounts/reset", x, 200)
		if call("accounts/export", x, 200).Body.String() == out {
			t.Fatal("credential unchanged")
		}
		if p.ID == "openvpn" {
			f.fail = true
			call("accounts/export", x, 409)
			f.fail = false
			var c Credential
			if json.Unmarshal([]byte(out), &c) != nil || !strings.Contains(c.Content, "<tls-crypt>") || x.AuthMode != certificateMode || c.Password != "" || !strings.Contains(c.Content, "<key>") || strings.Contains(c.Content, "auth-user-pass") {
				t.Fatal("unexpected default OpenVPN profile")
			}
			req := map[string]any{"ID": x.ID, "Protocol": p.ID, "AuthMode": passwordMode}
			call("accounts/edit", req, 409)
			req["Login"] = "vpn-user"
			call("accounts/edit", req, 409)
			req["Password"] = "short"
			call("accounts/edit", req, 409)
			password := token(15)
			req["Password"] = password
			call("accounts/edit", req, 200)
			check := func() {
				t.Helper()
				if json.Unmarshal(call("accounts/export", x, 200).Body.Bytes(), &c) != nil || c.Username != "vpn-user" || c.Password != password || !strings.Contains(c.Content, "auth-user-pass") || strings.Contains(c.Content, password) || strings.Contains(c.Content, "<key>") {
					t.Fatal("invalid password export")
				}
				users, err := render(p, f.peers)
				if err != nil || !verifyOpenVPN("vpn-user\n"+password+"\n", "", users) || verifyOpenVPN("vpn-user\nwrong\n", "", users) || strings.Contains(users, password) {
					t.Fatal("password verification failed")
				}
				overview := call("overview", nil, 200).Body.String()
				if strings.Contains(overview, password) || strings.Contains(overview, f.peers[0].Key) {
					t.Fatal("secret exposed")
				}
			}
			check()
			delete(req, "Password")
			call("accounts/edit", req, 200)
			check()
			call("accounts/create", map[string]any{"Name": "other", "Protocol": p.ID, "AuthMode": passwordMode, "Login": "vpn-user", "Password": password}, 409)
			req["Login"] = "new-login"
			call("accounts/edit", req, 409)
			req["Login"] = ""
			req["AuthMode"] = certificateMode
			call("accounts/edit", req, 200)
			if !strings.HasPrefix(f.peers[0].Key, "cert:") {
				t.Fatal("password not revoked")
			}
		}
		call("accounts/toggle", x, 200)
		call("accounts/export", x, 409)
		call("accounts/toggle", x, 200)
		x.Expires = time.Now().Unix() - 1
		call("accounts/edit", x, 200)
		if len(f.peers) != 0 {
			t.Fatal("expired account still active")
		}
		call("accounts/export", x, 409)
		call("accounts/delete", x, 200)
	}
	custom := map[string]any{"Protocol": "openvpn", "Name": "my-device", "AuthMode": passwordMode, "Login": "my-login"}
	call("accounts/create", custom, 409)
	custom["Password"] = token(16)
	call("accounts/create", custom, 200)
	var saved Account
	if a.db.Where("protocol = ?", "openvpn").First(&saved).Error != nil || saved.Login != "my-login" || saved.AuthMode != passwordMode {
		t.Fatal("custom login not saved")
	}
	call("accounts/toggle", saved, 200)
	custom["Name"] = "new-device"
	call("accounts/create", custom, 409)
	call("accounts/delete", saved, 200)
	call("password", map[string]string{"Old": login["Password"], "New": token(20)}, 200)
	if _, err := os.Stat(dir + "/initial-password"); !os.IsNotExist(err) {
		t.Fatal("initial password retained")
	}
	call("overview", nil, 401)
}
