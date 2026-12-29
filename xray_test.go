package main

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func profileText(t *testing.T, id, content string) string {
	t.Helper()
	if id == "ss" || id == "ss2022" || id == "tuic" {
		u, e := url.Parse(content)
		if e != nil || u.User == nil {
			t.Fatal("invalid URI")
		}
		if id == "ss" {
			b, e := base64.RawURLEncoding.DecodeString(u.User.Username())
			if e != nil {
				t.Fatal(e)
			}
			return string(b) + "@" + u.Host
		}
		pw, _ := u.User.Password()
		return u.User.Username() + ":" + pw + "@" + u.Host
	}
	if id != "vmess" {
		return content
	}
	payload, ok := strings.CutPrefix(content, "vmess://")
	b, err := base64.StdEncoding.DecodeString(payload)
	if !ok || err != nil {
		t.Fatal("invalid VMess link")
	}
	return string(b)
}

func TestXrayProfiles(t *testing.T) {
	const host = "panel.example.org"
	for _, id := range []string{"vless", "vmess", "trojan"} {
		t.Run(id, func(t *testing.T) {
			p := *find(id)
			d := p.Engine.(xray)
			a := Account{Name: "User-01", Protocol: id}
			s := d.Issue()
			peer := d.Entry(a, s)
			other := peer
			other.Name = "user-01"
			if _, err := render(p, []Peer{peer, other}); err == nil {
				t.Fatal("accepted duplicate credential")
			}
			other.Key = d.Issue()
			data, err := render(p, []Peer{peer, other})
			if err != nil {
				t.Fatal(err)
			}
			var config struct {
				Inbounds []struct {
					Protocol, Listen string
					Settings         struct {
						Clients    []map[string]string
						Decryption string
					}
					StreamSettings struct {
						Network    string
						WSSettings struct{ Path string }
					}
				}
			}
			if json.Unmarshal([]byte(data), &config) != nil || len(config.Inbounds) != 2 {
				t.Fatal("invalid Xray config")
			}
			in := config.Inbounds[0]
			path := "/vgate-ws/" + id
			if in.Protocol != id || in.Listen != "/run/vgate-"+id+"/ws.sock,0666" || in.StreamSettings.Network != "ws" || in.StreamSettings.WSSettings.Path != path || config.Inbounds[1].Listen != d.dir()+"stats.sock,0600" {
				t.Fatal("bad service endpoints")
			}
			field := "id"
			if id == "trojan" {
				field = "password"
			}
			clients := in.Settings.Clients
			if len(clients) != 2 || clients[0][field] != s || clients[0]["email"] == clients[1]["email"] {
				t.Fatal("incorrect client mapping")
			}
			content := d.Export(a, s, host, Runtime{}).Content
			if id == "vmess" {
				var v map[string]string
				if json.Unmarshal([]byte(profileText(t, id, content)), &v) != nil || v["id"] != s || v["aid"] != "0" || v["tls"] != "tls" || v["net"] != "ws" || v["add"] != host || v["sni"] != host || v["port"] != "443" || v["path"] != path {
					t.Fatal("invalid VMess profile")
				}
			} else {
				u, err := url.Parse(content)
				if err != nil || u.Scheme != id || u.Host != host+":443" || u.Fragment != a.Name || u.User.Username() != s || u.Query().Get("security") != "tls" || u.Query().Get("sni") != host || u.Query().Get("type") != "ws" || u.Query().Get("path") != path {
					t.Fatal("invalid URI")
				}
				if id == "vless" && (in.Settings.Decryption != "none" || u.Query().Get("encryption") != "none") {
					t.Fatal("invalid VLESS encryption")
				}
			}
			empty, err := render(p, nil)
			if err != nil || !strings.Contains(empty, `"clients":[]`) {
				t.Fatal("empty config missing")
			}
			if bin := os.Getenv("XRAY_BIN"); bin != "" {
				for _, cfg := range []string{empty, data} {
					file := t.TempDir() + "/config.json"
					if err := os.WriteFile(file, []byte(cfg), 0600); err != nil {
						t.Fatal(err)
					}
					if out, err := exec.Command(bin, "run", "-test", "-config", file).CombinedOutput(); err != nil {
						t.Fatalf("xray: %v: %s", err, out)
					}
				}
			}
		})
	}
}

func TestXrayTraffic(t *testing.T) {
	const raw = `{"stats":{"user":{"4162":{"uplink":12,"downlink":23}}}}`
	rows, err := parseXray(strings.NewReader(raw))
	if err != nil || len(rows["Ab"]) != 1 {
		t.Fatal("missing user stats")
	}
	var x = Account{Protocol: "vless", Name: "Ab"}
	for _, now := range []int64{1000, 1100, 1181} {
		c, err := x.accumulate("gen", rows[x.Name], now)
		if err != nil || (c.State == "online") != (now < 1180) || x.Uploaded != 12 || x.Downloaded != 23 || x.LastSeen != 1000 {
			t.Fatal("wrong traffic or activity")
		}
	}
	for _, bad := range []string{`{}`, strings.Replace(raw, "12", "-1", 1), strings.Replace(raw, "uplink", "other", 1), strings.Replace(raw, "4162", ".abc", 1)} {
		if _, err := parseXray(strings.NewReader(bad)); err == nil {
			t.Fatal("accepted invalid metrics")
		}
	}
}
