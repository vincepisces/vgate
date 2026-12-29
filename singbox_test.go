package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSingConfigurations(t *testing.T) {
	dir := os.Getenv("VGATE_FIXTURES")
	var outbounds []node
	var tags []string
	for _, p := range catalog {
		if !subscribable(p.ID) && !isSing(p.ID) {
			continue
		}
		a := Account{Name: "user-01", Protocol: p.ID}
		s := p.Engine.Issue()
		server, controller := sing("ss2022").Issue(), token(24)
		clash, out, uri := proxyNode(a, s, "panel.example.org", server)
		if uri == "" || clash["name"] != out["tag"] {
			t.Fatal(p.ID)
		}
		if subscribable(p.ID) {
			outbounds = append(outbounds, out)
			tags = append(tags, out["tag"].(string))
		}
		d, ok := p.Engine.(sing)
		if !ok {
			continue
		}
		peers := []Peer{d.Entry(a, s), d.Entry(Account{Name: "user-02"}, d.Issue())}
		raw, err := renderKeys(p, peers, server, controller)
		if err != nil {
			t.Fatal(err)
		}
		empty, e := renderKeys(p, nil, server, controller)
		if e != nil || !strings.Contains(empty, `"inbounds":[]`) {
			t.Fatal("empty listener")
		}
		if d.local() && (!strings.Contains(raw, `"listen":"127.0.0.1"`) || subscribable(p.ID)) {
			t.Fatal("plaintext listener exposed")
		}
		if d.tls() && !strings.Contains(raw, "certificate_path") {
			t.Fatal("missing certificate")
		}
		if dir != "" {
			if d.local() {
				out["type"] = d.kind()
				out["username"] = a.Name
				delete(out, "tls")
			}
			b, _ := json.Marshal(out)
			for suffix, text := range map[string]string{"server": raw, "empty": empty, "out": string(b)} {
				if e := os.WriteFile(filepath.Join(dir, p.ID+"-"+suffix+".json"), []byte(text), 0600); e != nil {
					t.Fatal(e)
				}
			}
		}
	}
	if dir != "" {
		b, _ := json.Marshal(node{"outbounds": append([]node{{"type": "selector", "tag": "VGATE", "outbounds": tags}}, outbounds...), "route": node{"final": "VGATE"}})
		if e := os.WriteFile(filepath.Join(dir, "all.json"), b, 0600); e != nil {
			t.Fatal(e)
		}
	}
}
func TestSingStatistics(t *testing.T) {
	const snapshot = `{"connections":[{"id":"4b6a9c7a-867d-46ff-b1ad-98176b96a734","upload":99,"download":123,"chains":["acct-6162"]}]}`
	rows, _, e := singSnapshot(strings.NewReader(snapshot), nil)
	if e != nil || len(rows["ab"]) != 1 || rows["ab"][0].Up != 99 || rows["ab"][0].Down != 123 {
		t.Fatal("bad stats")
	}
	if _, _, e = singSnapshot(strings.NewReader(strings.Replace(snapshot, "acct-", "wrong-", 1)), nil); e == nil {
		t.Fatal("unknown account mapping")
	}
}

func TestIPLimits(t *testing.T) {
	const id = "4b6a9c7a-867d-46ff-b1ad-98176b96a73"
	conn := func(last, ip, name, second string) node {
		return node{"id": id + last, "start": "2026-01-01T00:00:0" + second + "Z", "metadata": node{"sourceIP": ip}, "chains": []string{"acct-" + name}}
	}
	conns := []node{conn("1", "192.0.2.2", "6162", "3"), conn("2", "192.0.2.1", "6162", "1"), conn("3", "::ffff:192.0.2.1", "6162", "4"), conn("4", "192.0.2.2", "6163", "2")}
	raw, _ := json.Marshal(node{"connections": conns})
	limits := map[string]int{"ab": 1, "ac": 1}
	rows, ids, e := singSnapshot(strings.NewReader(string(raw)), limits)
	if e != nil || len(rows["ab"]) != 3 || len(ids) != 1 || ids[0] != id+"1" {
		t.Fatal(rows, ids, e)
	}
	if _, ids, e = singSnapshot(strings.NewReader(strings.Replace(string(raw), id+"1", "../", 1)), limits); e == nil || len(ids) > 0 {
		t.Fatal("unsafe close")
	}
}
func TestAccountLimits(t *testing.T) {
	a, call := testAPI(t)
	f := a.engine.(*fakeAgent)
	args := Account{Name: "limits", Protocol: "wireguard", UploadMbps: 5, DownloadMbps: 10}
	call("/api/accounts/create", args, 200, "")
	s, e := render(*find("wireguard"), f.peers)
	if e != nil || !strings.Contains(s, "# rate 2 5 10\n") {
		t.Fatal("rate missing")
	}
	args.Protocol = "ss"
	call("/api/accounts/create", args, 400, "")
	args.UploadMbps, args.DownloadMbps, args.MaxIPs = 0, 0, 2
	call("/api/accounts/create", args, 200, "")
	if f.peers[0].MaxIPs != 2 {
		t.Fatal("missing limit")
	}
	args.Protocol = "http"
	call("/api/accounts/create", args, 400, "")
	args.Protocol = "tuic"
	args.MaxIPs = 257
	call("/api/accounts/create", args, 400, "")
}
