package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const sock = "/run/vgate/agent.sock"
const base = "/etc/vgate/services/"

//go:embed deploy/driver.sh
var driver string

//go:embed deploy/network.sh
var network string

//go:embed deploy/rates.sh
var rates string

type Request struct {
	ID, Action string
	Peers      []Peer
}
type Engine interface{ Call(Request) Runtime }
type simulator struct {
	sync.Mutex
	states map[string]string
}

func (s *simulator) Call(q Request) Runtime {
	if q.Action != "status" && q.Action != "sync" {
		time.Sleep(time.Second)
	}
	s.Lock()
	defer s.Unlock()
	switch q.Action {
	case "profile":
		return Runtime{Public: "DEMO-ONLY", TLSCrypt: demoTLSCrypt()}
	case "issue":
		return Runtime{Client: clientPEM(random(32), random(32))}
	case "install", "start", "restart":
		s.states[q.ID] = "running"
	case "stop":
		s.states[q.ID] = "stopped"
	case "remove":
		delete(s.states, q.ID)
	}
	v := s.states[q.ID]
	if v == "" {
		v = "absent"
	}
	if q.ID == "ss2022" {
		return Runtime{State: v, Public: "AAAAAAAAAAAAAAAAAAAAAA=="}
	}
	return Runtime{State: v, Public: "DEMO-ONLY"}
}

type socketEngine struct{}

func (socketEngine) Call(q Request) Runtime {
	bad := Runtime{State: "unknown", Error: "系统服务未响应，请检查 vgate-agent"}
	c, e := net.DialTimeout("unix", sock, 2*time.Second)
	if e != nil {
		return bad
	}
	defer c.Close()
	timeout := 8 * time.Minute
	if q.Action == "status" || q.Action == "traffic" {
		timeout = 3 * time.Second
	}
	c.SetDeadline(time.Now().Add(timeout))
	var r Runtime
	if json.NewEncoder(c).Encode(q) != nil || json.NewDecoder(c).Decode(&r) != nil {
		return bad
	}
	return r
}
func read(path string) string { b, _ := os.ReadFile(path); return strings.TrimSpace(string(b)) }
func write(path, s string) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".tmp")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.WriteString(s)
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	return os.Rename(f.Name(), path)
}
func installNetwork() {
	if os.Geteuid() != 0 {
		log.Fatal("agent requires root")
	}
	must(os.MkdirAll(base, 0755))
	must(os.Chmod(base, 0755))
	must(write(base+"network", network))
	must(os.Chmod(base+"network", 0755))
	must(write(base+"rates", rates))
	must(os.Chmod(base+"rates", 0700))
}
func runAgent() {
	installNetwork()
	group, e := user.LookupGroup("vgate")
	must(e)
	gid, e := strconv.Atoi(group.Gid)
	must(e)
	os.Remove(sock)
	ln, e := net.Listen("unix", sock)
	must(e)
	must(os.Chown(sock, 0, gid))
	must(os.Chmod(sock, 0660))
	for _, p := range catalog {
		go func() {
			for {
				expire(p)
				time.Sleep(15 * time.Second)
			}
		}()
	}
	for {
		c, e := ln.Accept()
		if e != nil {
			log.Fatal(e)
		}
		go func() {
			defer c.Close()
			c.SetReadDeadline(time.Now().Add(5 * time.Second))
			var q Request
			if json.NewDecoder(io.LimitReader(c, 128<<10)).Decode(&q) == nil {
				json.NewEncoder(c).Encode(handle(q))
			}
		}()
	}
}

var locks sync.Map

func lock(id string) *sync.Mutex {
	v, _ := locks.LoadOrStore(id, &sync.Mutex{})
	return v.(*sync.Mutex)
}
func state(id string) Runtime {
	r := Runtime{State: "absent"}
	if _, e := os.Stat(base + id + "/installed"); e != nil {
		return r
	}
	r.State = "stopped"
	if exec.Command("systemctl", "is-active", "--quiet", "vgate-"+id+".service").Run() == nil {
		r.State = "running"
	}
	r.Public = read(base + id + "/public")
	return r
}
func handle(q Request) Runtime {
	p := find(q.ID)
	bad := Runtime{Error: "协议操作无效"}
	if p == nil {
		return bad
	}
	if q.Action == "status" {
		return state(q.ID)
	}
	if q.Action == "traffic" {
		return traffic(q.ID)
	}
	issue := q.ID == "openvpn" && q.Action == "issue"
	profile := q.ID == "openvpn" && q.Action == "profile"
	if actions[q.Action] == "" && q.Action != "sync" && !issue && !profile {
		return bad
	}
	l := lock(q.ID)
	l.Lock()
	defer l.Unlock()
	s := state(q.ID)
	if (q.Action == "install") != (s.State == "absent") {
		return bad
	}
	if profile {
		return Runtime{Public: s.Public, TLSCrypt: read(base + "openvpn/tc.key")}
	}
	if issue {
		return issueClient(s.Public, read(base+"openvpn/ca.key"))
	}
	if q.Action == "sync" {
		if err := apply(*p, q.Peers); err != nil {
			return Runtime{Error: err.Error()}
		}
	} else {
		if q.Action == "install" {
			if !portAvailable(*p) {
				return Runtime{Error: "端口已占用，安装已取消"}
			}
		}
		if err := run(q.ID, q.Action); err != nil {
			return Runtime{Error: err.Error()}
		}
	}
	return state(q.ID)
}
func portAvailable(p Protocol) bool {
	// WSS services reuse Nginx on 443 and bind only Unix sockets.
	if isSing(p.ID) {
		l, e := net.Listen("tcp4", sing(p.ID).controller())
		if e != nil {
			return false
		}
		l.Close()
	}
	if p.ID == "ikev2" {
		l, e := net.ListenPacket("udp4", ":4500")
		if e != nil {
			return false
		}
		defer l.Close()
	}
	addr := fmt.Sprintf(":%d", p.Port)
	if strings.Contains(p.Transport, "UDP") {
		l, e := net.ListenPacket("udp4", addr)
		if e != nil {
			return false
		}
		l.Close()
	}
	if strings.Contains(p.Transport, "TCP") {
		l, e := net.Listen("tcp4", addr)
		if e != nil {
			return false
		}
		l.Close()
	}
	return true
}
func run(id, op string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 7*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/bin/bash", "-eu", "-o", "pipefail", "-c", driver, "vgate-driver", id, op)
	if op == "upgrade" {
		cmd.Stdin = strings.NewReader(network)
	} else if op == "install" && id == "ikev2" {
		cmd.Stdin = strings.NewReader(ikeConfig(nil))
	} else if op == "install" && isSing(id) {
		server, secret := sing("ss2022").Issue(), token(24)
		data, err := sing(id).config(nil, server, secret)
		if err != nil {
			return err
		}
		cmd.Stdin = strings.NewReader(server + "\n" + secret + "\n" + data)
	} else if op == "install" && isXray(id) {
		data, err := xray(id).config(nil)
		if err != nil {
			return err
		}
		cmd.Stdin = strings.NewReader(data)
	}
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if e := cmd.Run(); e != nil {
		log.Printf("%s %s failed: %v", id, op, e)
		return errors.New("执行失败，请检查 vgate-agent 系统日志")
	}
	return nil
}
func render(p Protocol, peers []Peer) (string, error) {
	if isSing(p.ID) {
		return renderKeys(p, peers, read(base+p.ID+"/public"), read(base+p.ID+"/controller"))
	}
	return renderKeys(p, peers, "", "")
}
func renderKeys(p Protocol, peers []Peer, server, secret string) (string, error) {
	if len(peers) > 253 {
		return "", errors.New("超出账号上限")
	}
	var b strings.Builder
	names := map[string]bool{}
	slots := map[int]bool{}
	for _, v := range peers {
		name := v.Name
		if p.ID == "openvpn" && strings.HasPrefix(v.Key, "cert:") {
			name = "cert:" + name
		}
		if !validLimits(p.ID, v.UploadMbps, v.DownloadMbps, v.MaxIPs) || !username.MatchString(v.Name) || !p.Engine.Valid(v) || names[name] || (v.Slot != 0 && slots[v.Slot]) {
			return "", errors.New("凭据格式无效")
		}
		names[name] = true
		slots[v.Slot] = true
		switch p.ID {
		case "wireguard":
			if v.UploadMbps > 0 || v.DownloadMbps > 0 {
				fmt.Fprintf(&b, "# rate %d %d %d\n", v.Slot, v.UploadMbps, v.DownloadMbps)
			}
			fmt.Fprintf(&b, "[Peer]\nPublicKey = %s\nAllowedIPs = 10.91.0.%d/32\n", v.Key, v.Slot)
		case "openvpn":
			fmt.Fprintf(&b, "%s %s\n", v.Name, v.Key)
		case "mtproxy":
			fmt.Fprintf(&b, "%q: %q,\n", v.Name, v.Key)
		}
	}
	if p.ID == "ikev2" {
		return ikeConfig(peers), nil
	}
	if d, ok := p.Engine.(xray); ok {
		return d.config(peers)
	}
	if d, ok := p.Engine.(sing); ok {
		return d.config(peers, server, secret)
	}
	return b.String(), nil
}
func apply(p Protocol, peers []Peer) error {
	data, e := render(p, peers)
	if e != nil {
		return e
	}
	dir := base + p.ID + "/"
	prev, e := os.ReadFile(dir + "entries")
	if e != nil {
		return e
	}
	j, _ := json.Marshal(peers)
	if string(prev) == data {
		return write(dir+"peers.json", string(j))
	}
	// If the new Xray config fails to start, a normal sync would skip the
	// failed unit. Restore a previously running service, never a stopped one.
	restore := "sync"
	if (isXray(p.ID) || isSing(p.ID) || p.ID == "ikev2") && state(p.ID).State == "running" {
		restore = "restart"
	}
	if e = write(dir+"entries", data); e != nil {
		return e
	}
	if e = run(p.ID, "sync"); e == nil {
		e = write(dir+"peers.json", string(j))
	}
	if e != nil {
		if write(dir+"entries", string(prev)) != nil || run(p.ID, restore) != nil {
			log.Print("restore failed; stopping ", p.ID)
			_ = run(p.ID, "stop")
		}
		return e
	}
	return nil
}
func expire(p Protocol) {
	l := lock(p.ID)
	l.Lock()
	defer l.Unlock()
	var peers []Peer
	if json.Unmarshal([]byte(read(base+p.ID+"/peers.json")), &peers) != nil {
		return
	}
	out := []Peer{}
	for _, v := range peers {
		if v.Expires == 0 || v.Expires > time.Now().Unix() {
			out = append(out, v)
		}
	}
	if len(out) < len(peers) {
		if e := apply(p, out); e != nil {
			log.Printf("expire %s: %v", p.ID, e)
			_ = run(p.ID, "stop")
		}
	}
}
