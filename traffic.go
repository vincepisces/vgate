package main

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Traffic remains on the local agent socket. Never forward status rows (IP
// addresses, public keys or certificate subjects) to the HTTP API.
type Traffic struct {
	Generation string
	Rows       map[string][]Reading
}
type Reading struct {
	Session          string
	Up, Down         int64
	Online           bool
	Since, Handshake int64
}

var errStats = errors.New("invalid traffic snapshot")

func traffic(id string) Runtime {
	bad := Runtime{State: "unknown", Error: "暂时无法采集连接状态"}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, err := os.Stat(base + id + "/installed"); err != nil {
		return bad
	}
	out, err := exec.CommandContext(ctx, "systemctl", "show", "-p", "ActiveState,InvocationID", "vgate-"+id+".service").Output()
	if err != nil {
		return bad
	}
	var gen, state string
	for _, line := range strings.Split(string(out), "\n") {
		if v, ok := strings.CutPrefix(line, "InvocationID="); ok {
			gen = v
		}
		if v, ok := strings.CutPrefix(line, "ActiveState="); ok {
			state = v
		}
	}
	if state == "inactive" || state == "failed" {
		return Runtime{State: "stopped"}
	}
	if state != "active" || gen == "" {
		return bad
	}
	var rows map[string][]Reading
	switch id {
	case "ikev2":
		rows, err = ikeTraffic(ctx)
	case "openvpn":
		raw, e := os.ReadFile("/run/vgate-openvpn.status")
		if e != nil {
			return bad
		}
		rows, err = parseOpenVPN(string(raw), time.Now().Unix())
	case "wireguard":
		transfers, e := exec.CommandContext(ctx, "wg", "show", "vgwg0", "transfer").Output()
		if e != nil {
			return bad
		}
		handshakes, e := exec.CommandContext(ctx, "wg", "show", "vgwg0", "latest-handshakes").Output()
		if e != nil {
			return bad
		}
		rows, err = parseWireGuard(string(transfers), string(handshakes), time.Now().Unix())
	case "mtproxy":
		if !strings.Contains(read(base+"mtproxy/config.py"), "\nMETRICS_PORT=18787\n") {
			return bad
		}
		rows, err = proxyTraffic(ctx)
	default:
		if isSing(id) {
			rows, err = sing(id).traffic(ctx)
			break
		}
		if !isXray(id) {
			return bad
		}
		rows, err = xray(id).traffic(ctx)
	}
	if err != nil {
		return bad
	}
	return Runtime{State: "running", Traffic: &Traffic{gen, rows}}
}

func number(s string) (int64, error) {
	n, e := strconv.ParseUint(s, 10, 63)
	return int64(n), e
}

// v3 is tab-separated. Use header names: newer OpenVPN releases add columns.
func parseOpenVPN(raw string, now int64) (map[string][]Reading, error) {
	if !strings.HasSuffix(raw, "\nEND\n") {
		return nil, errStats
	}
	rows := map[string][]Reading{}
	cols := map[string]int{}
	fresh := false
	for _, line := range strings.Split(raw, "\n") {
		f := strings.Split(line, "\t")
		switch f[0] {
		case "TIME":
			if len(f) != 3 {
				return nil, errStats
			}
			ts, e := number(f[2])
			fresh = e == nil && ts <= now+2 && now-ts <= 15
		case "HEADER":
			if len(f) < 3 || f[1] != "CLIENT_LIST" {
				continue
			}
			for i, k := range f[2:] {
				cols[k] = i + 1
			}
			for _, k := range []string{"Common Name", "Username", "Virtual Address", "Bytes Received", "Bytes Sent", "Connected Since (time_t)", "Client ID"} {
				if cols[k] == 0 {
					return nil, errStats
				}
			}
		case "CLIENT_LIST":
			if len(cols) == 0 || len(f) != len(cols)+1 {
				return nil, errStats
			}
			get := func(k string) string { return f[cols[k]] }
			// A TLS handshake in progress also appears in CLIENT_LIST.
			if get("Virtual Address") == "" {
				continue
			}
			cn, login := get("Common Name"), get("Username")
			key := "user:" + login
			if login == "" || (login == "UNDEF" && cn != "UNDEF" && cn != "") {
				key = "cert:" + cn
			}
			up, e1 := number(get("Bytes Received"))
			down, e2 := number(get("Bytes Sent"))
			since, e3 := number(get("Connected Since (time_t)"))
			if e1 != nil || e2 != nil || e3 != nil || since <= 0 {
				return nil, errStats
			}
			session := get("Connected Since (time_t)") + ":" + get("Client ID")
			rows[key] = append(rows[key], Reading{Session: session, Up: up, Down: down, Online: true, Since: since})
		}
	}
	if !fresh || len(cols) == 0 {
		return nil, errStats
	}
	return rows, nil
}

func parseWireGuard(transfers, handshakes string, now int64) (map[string][]Reading, error) {
	seen := map[string]int64{}
	for line := range strings.Lines(handshakes) {
		f := strings.Fields(line)
		if len(f) != 2 {
			return nil, errStats
		}
		t, e := number(f[1])
		if e != nil {
			return nil, errStats
		}
		seen[f[0]] = t
	}
	rows := map[string][]Reading{}
	for line := range strings.Lines(transfers) {
		f := strings.Fields(line)
		if len(f) != 3 {
			return nil, errStats
		}
		up, e1 := number(f[1])
		down, e2 := number(f[2])
		t, ok := seen[f[0]]
		if !ok || e1 != nil || e2 != nil {
			return nil, errStats
		}
		rows[f[0]] = []Reading{{Up: up, Down: down, Online: t > 0 && now >= t && now-t <= 180, Handshake: t}}
	}
	if len(rows) != len(seen) {
		return nil, errStats
	}
	return rows, nil
}

// The pinned MTProxy serves a Prometheus response immediately on connect.
func proxyTraffic(ctx context.Context) (map[string][]Reading, error) {
	c, e := (&net.Dialer{}).DialContext(ctx, "tcp4", "127.0.0.1:18787")
	if e != nil {
		return nil, e
	}
	defer c.Close()
	deadline, _ := ctx.Deadline()
	c.SetDeadline(deadline)
	resp, e := http.ReadResponse(bufio.NewReader(io.LimitReader(c, 1<<20)), nil)
	if e != nil {
		return nil, e
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || resp.ContentLength <= 0 || resp.ContentLength > 1<<20 {
		return nil, errStats
	}
	data, e := io.ReadAll(resp.Body)
	if e != nil {
		return nil, e
	}
	return parseProxy(string(data))
}

var proxyMetric = regexp.MustCompile(`^mtprotoproxy_user_(connects_curr|octets_from|octets_to)\{user="([a-zA-Z0-9_.-]{2,32})"\} ([0-9]+)$`)

func parseProxy(raw string) (map[string][]Reading, error) {
	rows := map[string][]Reading{}
	fields := map[string]int{}
	for line := range strings.Lines(raw) {
		m := proxyMetric.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			continue
		}
		n, e := number(m[3])
		if e != nil {
			return nil, e
		}
		key := m[2]
		if rows[key] == nil {
			rows[key] = []Reading{{}}
		}
		r := &rows[key][0]
		switch m[1] {
		case "connects_curr":
			r.Online = n > 0
			fields[key] |= 1
		case "octets_from":
			r.Up = n
			fields[key] |= 2
		case "octets_to":
			r.Down = n
			fields[key] |= 4
		}
	}
	if len(rows) == 0 {
		return nil, errStats
	}
	for _, v := range fields {
		if v != 7 {
			return nil, errStats
		}
	}
	return rows, nil
}
