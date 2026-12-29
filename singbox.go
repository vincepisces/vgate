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
	"strconv"
	"strings"
	"time"
)

// Separate services keep account changes and failures scoped to one protocol.
type sing string

func isSing(id string) bool {
	p := find(id)
	if p == nil {
		return false
	}
	_, ok := p.Engine.(sing)
	return ok
}
func (d sing) local() bool { return d == "socks5" || d == "http" }
func (d sing) tls() bool   { return !d.local() && d != "ss" && d != "ss2022" }
func (d sing) kind() string {
	switch d {
	case "ss", "ss2022":
		return "shadowsocks"
	case "socks5":
		return "socks"
	case "https":
		return "http"
	}
	return string(d)
}
func (d sing) method() string {
	if d == "ss2022" {
		return "2022-blake3-aes-128-gcm"
	}
	return "aes-256-gcm"
}
func (d sing) Issue() string {
	switch d {
	case "ss2022":
		return base64.StdEncoding.EncodeToString(random(16))
	case "tuic":
		return xray("vless").Issue() + ":" + token(24)
	}
	return token(24)
}
func (d sing) Entry(a Account, s string) Peer { return Peer{a.Name, s, 0, a.Expires} }
func (d sing) Valid(p Peer) bool {
	switch d {
	case "ss2022":
		v, e := base64.StdEncoding.Strict().DecodeString(p.Key)
		return e == nil && len(p.Key) == 24 && len(v) == 16
	case "tuic":
		id, pw, ok := strings.Cut(p.Key, ":")
		return ok && uuid4.MatchString(id) && trojanKey.MatchString(pw)
	}
	return trojanKey.MatchString(p.Key)
}
func (d sing) password(key, server string) string {
	if d == "ss2022" {
		if !d.Valid(Peer{Key: server}) {
			return ""
		}
		return server + ":" + key
	}
	return key
}
func (d sing) Export(a Account, s, host string, r Runtime) Credential {
	if !d.Valid(Peer{Key: s}) {
		return Credential{}
	}
	key := d.password(s, r.Public)
	if key == "" {
		return Credential{}
	}
	if d.local() {
		host = "127.0.0.1"
	}
	u := url.URL{Scheme: string(d), Host: net.JoinHostPort(host, strconv.Itoa(find(string(d)).Port)), Fragment: a.Name, User: url.User(key)}
	if d.tls() && d != "https" {
		u.RawQuery = url.Values{"sni": {host}}.Encode()
	}
	switch d {
	case "ss":
		u.User = url.User(base64.RawURLEncoding.EncodeToString([]byte(d.method() + ":" + key)))
	case "ss2022":
		u.Scheme = "ss"
		u.User = url.UserPassword(d.method(), key)
	case "tuic":
		uuid, pw, _ := strings.Cut(key, ":")
		u.User = url.UserPassword(uuid, pw)
	case "socks5", "http", "https":
		u.User = url.UserPassword(a.Name, key)
	}
	return Credential{Content: u.String()}
}
func (d sing) nodes(a Account, key, host, server string, clash, box node) (node, node, string) {
	pw := d.password(key, server)
	if pw == "" {
		return nil, nil, ""
	}
	box["type"] = d.kind()
	clash["password"], box["password"] = pw, pw
	if d.tls() {
		box["tls"] = node{"enabled": true, "server_name": host}
		clash["sni"] = host
	}
	switch d {
	case "ss", "ss2022":
		clash["type"] = "ss"
		clash["cipher"], box["method"] = d.method(), d.method()
		clash["udp"] = true
	case "tuic":
		id, pass, _ := strings.Cut(key, ":")
		clash["uuid"], box["uuid"] = id, id
		clash["password"], box["password"] = pass, pass
	case "https":
		clash["type"] = "http"
		clash["tls"] = true
		clash["username"], box["username"] = a.Name, a.Name
	}
	return clash, box, d.Export(a, key, host, Runtime{Public: server}).Content
}
func (d sing) controller() string { return fmt.Sprintf("127.0.0.1:%d", 20000+find(string(d)).Port) }
func (d sing) config(peers []Peer, server, secret string) (string, error) {
	if !sing("ss2022").Valid(Peer{Key: server}) || !trojanKey.MatchString(secret) {
		return "", errors.New("服务密钥缺失")
	}
	users := []node{}
	out := []node{}
	in := []node{}
	rules := []node{{"action": "resolve", "strategy": "ipv4_only"}, {"ip_is_private": true, "action": "reject"}, {"ip_cidr": []string{"0.0.0.0/8", "100.64.0.0/10", "169.254.0.0/16", "224.0.0.0/3", "::/0"}, "action": "reject"}}
	keys := map[string]bool{}
	for _, p := range peers {
		if !username.MatchString(p.Name) || !d.Valid(p) || keys[p.Key] {
			return "", errors.New("凭据格式无效或重复")
		}
		keys[p.Key] = true
		user := node{"name": p.Name, "password": p.Key}
		if d.local() || d == "https" {
			delete(user, "name")
			user["username"] = p.Name
		}
		if d == "tuic" {
			id, pw, _ := strings.Cut(p.Key, ":")
			user["uuid"], user["password"] = id, pw
		}
		users = append(users, user)
		tag := "acct-" + hex.EncodeToString([]byte(p.Name))
		out = append(out, node{"type": "direct", "tag": tag})
		rules = append(rules, node{"auth_user": []string{p.Name}, "action": "route", "outbound": tag})
	}
	rules = append(rules, node{"action": "reject"})
	// Empty HTTP/SOCKS users means anonymous access. Remove the listener entirely.
	if len(users) > 0 {
		listener := node{"type": d.kind(), "listen": "0.0.0.0", "listen_port": find(string(d)).Port, "users": users}
		if d.local() {
			listener["listen"] = "127.0.0.1"
		}
		if d == "ss" || d == "ss2022" {
			listener["method"] = d.method()
		}
		if d == "ss2022" {
			listener["password"] = server
		}
		if d.tls() {
			dir := "/run/credentials/vgate-" + string(d) + ".service/"
			listener["tls"] = node{"enabled": true, "certificate_path": dir + "cert.pem", "key_path": dir + "key.pem"}
		}
		in = append(in, listener)
	}
	config := node{"log": node{"level": "error"}, "inbounds": in, "outbounds": out, "route": node{"rules": rules}, "experimental": node{"clash_api": node{"external_controller": d.controller(), "secret": secret}}}
	raw, err := json.Marshal(config)
	return string(raw), err
}
func (d sing) traffic(ctx context.Context) (map[string][]Reading, error) {
	secret := read(base + string(d) + "/controller")
	if !trojanKey.MatchString(secret) {
		return nil, errStats
	}
	req, _ := http.NewRequestWithContext(ctx, "GET", "http://"+d.controller()+"/connections", nil)
	req.Header.Set("Authorization", "Bearer "+secret)
	tr := &http.Transport{DisableKeepAlives: true}
	resp, e := tr.RoundTrip(req)
	if e != nil {
		return nil, e
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, errStats
	}
	return parseSing(resp.Body)
}
func parseSing(r io.Reader) (map[string][]Reading, error) {
	var v struct {
		Connections []struct {
			ID               string
			Start            time.Time
			Upload, Download int64
			Chains           []string
		}
	}
	if json.NewDecoder(io.LimitReader(r, 8<<20)).Decode(&v) != nil || v.Connections == nil {
		return nil, errStats
	}
	rows := map[string][]Reading{}
	for _, c := range v.Connections {
		if len(c.Chains) != 1 || !strings.HasPrefix(c.Chains[0], "acct-") || !uuid4.MatchString(c.ID) || c.Upload < 0 || c.Download < 0 {
			return nil, errStats
		}
		n, e := hex.DecodeString(c.Chains[0][5:])
		if e != nil || !username.Match(n) {
			return nil, errStats
		}
		name := string(n)
		rows[name] = append(rows[name], Reading{Session: c.ID, Up: c.Upload, Down: c.Download, Since: c.Start.Unix(), Online: true})
	}
	return rows, nil
}
