package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIKEv2(t *testing.T) {
	d := ikev2{}
	a, b := Account{Name: "User-01"}, Account{Name: "user-01"}
	key, other := d.Issue(), d.Issue()
	client := d.Export(a, key, "192.0.2.1", Runtime{})
	peers := []Peer{d.Entry(a, key), d.Entry(b, other)}
	config, err := render(*find("ikev2"), peers)
	if err != nil || !strings.Contains(config, key) || strings.Contains(client.Content, other) || !strings.Contains(client.Content, key) || strings.Count(config, "unique = replace") != 2 {
		t.Fatal("identity isolation")
	}
	if dir := os.Getenv("VGATE_FIXTURES"); dir != "" {
		for file, data := range map[string]string{"entries": config, "client.conf": client.Content, "revoked": ikeConfig(peers[1:]), "empty": ikeConfig(nil)} {
			if err := os.WriteFile(filepath.Join(dir, file), []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	raw := "list-sa event {vg-6162 {uniqueid=1 state=ESTABLISHED remote-id=vg-6162.invalid child-sas {tunnel-1 {name=tunnel uniqueid=3 state=INSTALLED bytes-in=120 bytes-out=421 install-time=10}}}}\nlist-sas reply {}"
	rows, e := parseIKE(raw, 500)
	if e != nil || len(rows["ab"]) != 1 || rows["ab"][0] != (Reading{Session: "3", Up: 120, Down: 421, Since: 490, Online: true}) {
		t.Fatal(rows, e)
	}
	for _, bad := range []string{"", strings.Replace(raw, "bytes-in=120", "bytes-in=-2", 1), strings.Replace(raw, "vg-6162.invalid", "other", 1)} {
		if _, err := parseIKE(bad, 500); err == nil {
			t.Fatal("bad stats")
		}
	}
}
