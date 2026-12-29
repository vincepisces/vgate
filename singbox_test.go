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
		b, _ := json.Marshal(node{"outbounds": outbounds})
		if e := os.WriteFile(filepath.Join(dir, "all.json"), b, 0600); e != nil {
			t.Fatal(e)
		}
	}
}
func TestSingStatistics(t *testing.T) {
	const snapshot = `{"connections":[{"id":"4b6a9c7a-867d-46ff-b1ad-98176b96a734","upload":99,"download":123,"chains":["acct-6162"]}]}`
	rows, e := parseSing(strings.NewReader(snapshot))
	if e != nil || len(rows["ab"]) != 1 || rows["ab"][0].Up != 99 || rows["ab"][0].Down != 123 {
		t.Fatal("bad stats")
	}
	if _, e = parseSing(strings.NewReader(strings.Replace(snapshot, "acct-", "wrong-", 1))); e == nil {
		t.Fatal("unknown account mapping")
	}
}
