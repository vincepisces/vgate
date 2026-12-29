package main

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
)

// Each protocol has its own process and sockets. Only Nginx terminates TLS.
type xray string

func isXray(id string) bool {
	p := find(id)
	if p == nil {
		return false
	}
	_, ok := p.Engine.(xray)
	return ok
}

func (d xray) path() string { return "/vgate-ws/" + string(d) }
func (d xray) dir() string  { return "/run/vgate-" + string(d) + "/" }
func (d xray) Issue() string {
	if d == "trojan" {
		return token(24)
	}
	b := random(16)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
func (d xray) Entry(a Account, s string) Peer { return Peer{Name: a.Name, Key: s, Expires: a.Expires} }

var uuid4 = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
var trojanKey = regexp.MustCompile(`^[A-Za-z0-9_-]{32}$`)

func (d xray) Valid(p Peer) bool {
	if d == "trojan" {
		return trojanKey.MatchString(p.Key)
	}
	return uuid4.MatchString(p.Key)
}
func (d xray) Export(a Account, s, host string, _ Runtime) Credential {
	if !d.Valid(d.Entry(a, s)) {
		return Credential{}
	}
	if d == "vmess" {
		// v2rayN v2 share format: standard Base64 of a JSON object.
		b, _ := json.Marshal(map[string]string{
			"v": "2", "ps": a.Name, "add": host, "port": "443", "id": s, "aid": "0", "scy": "auto",
			"net": "ws", "type": "none", "host": host, "path": d.path(), "tls": "tls", "sni": host, "alpn": "http/1.1",
		})
		return Credential{Content: "vmess://" + base64.StdEncoding.EncodeToString(b)}
	}
	q := url.Values{"type": {"ws"}, "security": {"tls"}, "sni": {host}, "host": {host}, "path": {d.path()}, "alpn": {"http/1.1"}}
	if d == "vless" {
		q.Set("encryption", "none")
	}
	u := url.URL{Scheme: string(d), User: url.User(s), Host: net.JoinHostPort(host, "443"), RawQuery: q.Encode(), Fragment: a.Name}
	return Credential{Content: u.String()}
}

// Xray treats email identifiers case-insensitively; vgate names are case sensitive.
func xrayUser(name string) string { return hex.EncodeToString([]byte(name)) }

func (d xray) config(peers []Peer) (string, error) {
	clients := make([]map[string]string, 0, len(peers))
	field := "id"
	if d == "trojan" {
		field = "password"
	}
	keys := map[string]bool{}
	for _, p := range peers {
		if keys[p.Key] {
			return "", errors.New("凭据重复")
		}
		keys[p.Key] = true
		clients = append(clients, map[string]string{"email": xrayUser(p.Name), field: p.Key})
	}
	settings := map[string]any{"clients": clients}
	if d == "vless" {
		settings["decryption"] = "none"
	}
	type object = map[string]any
	blocked := []string{
		"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16",
		"172.16.0.0/12", "192.168.0.0/16", "224.0.0.0/3",
		"::/96", "64:ff9b::/96", "fc00::/7", "fe80::/10", "ff00::/8",
	}
	config := object{
		"log": object{"loglevel": "warning", "access": "none"},
		"inbounds": []object{
			{
				"listen": d.dir() + "ws.sock,0666", "protocol": d, "settings": settings,
				"streamSettings": object{"network": "ws", "wsSettings": object{"path": d.path()}},
			},
			// Only the agent and this service can access the metrics endpoint.
			{
				"listen": d.dir() + "stats.sock,0600", "tag": "stats-in", "protocol": "dokodemo-door",
				"settings": object{"address": "127.0.0.1", "port": 80, "network": "tcp"},
			},
		},
		"stats":   object{},
		"metrics": object{"tag": "stats-out"},
		"policy":  object{"levels": object{"0": object{"statsUserUplink": true, "statsUserDownlink": true}}},
		"routing": object{"rules": []object{{"inboundTag": []string{"stats-in"}, "outboundTag": "stats-out"}}},
		"outbounds": []object{{
			"protocol":       "freedom",
			"streamSettings": object{"sockopt": object{"domainStrategy": "ForceIP"}},
			"settings":       object{"firewall": []object{{"action": "block", "ip": blocked}}},
		}},
	}
	b, err := json.Marshal(config)
	return string(b), err
}

func (d xray) traffic(ctx context.Context) (map[string][]Reading, error) {
	tr := &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", d.dir()+"stats.sock")
	}}
	req, _ := http.NewRequestWithContext(ctx, "GET", "http://localhost/debug/vars", nil)
	resp, err := tr.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errStats
	}
	return parseXray(resp.Body)
}

func parseXray(r io.Reader) (map[string][]Reading, error) {
	var snapshot struct {
		Stats struct {
			User map[string]struct{ Uplink, Downlink *int64 }
		}
	}
	if json.NewDecoder(io.LimitReader(r, 1<<20)).Decode(&snapshot) != nil || snapshot.Stats.User == nil {
		return nil, errStats
	}
	rows := map[string][]Reading{}
	for id, v := range snapshot.Stats.User {
		name, err := hex.DecodeString(id)
		if err != nil || !username.Match(name) || v.Uplink == nil || v.Downlink == nil || *v.Uplink < 0 || *v.Downlink < 0 {
			return nil, errStats
		}
		rows[string(name)] = []Reading{{Session: "xray", Up: *v.Uplink, Down: *v.Downlink}}
	}
	return rows, nil
}
