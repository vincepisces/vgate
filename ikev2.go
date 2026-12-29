package main

import (
	"context"
	"encoding/hex"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// Use a separate, randomly generated PSK and exact IKE identity for each account.
// Hex avoids case-folding user names in FQDN identities.
type ikev2 struct{}

func (ikev2) Issue() string                  { return token(32) }
func (ikev2) Entry(a Account, s string) Peer { return Peer{Name: a.Name, Key: s, Expires: a.Expires} }

var ikeKey = regexp.MustCompile(`^[a-zA-Z0-9_-]{43}$`)

func (ikev2) Valid(p Peer) bool { return ikeKey.MatchString(p.Key) }
func ikeSecret(id, s string) string {
	return fmt.Sprintf(` ike-%s {
  id = @vg-%s.invalid
  secret = "vg-%s"
 }
`, id, id, s)
}
func (ikev2) Export(a Account, s, host string, _ Runtime) Credential {
	id := hex.EncodeToString([]byte(a.Name))
	return Credential{Filename: a.Name + ".conf", Content: fmt.Sprintf(`# IKEv2 / strongSwan swanctl
connections {
 vgate {
  version = 2
  remote_addrs = %s
  vips = 0.0.0.0
  local {
   auth = psk
   id = @vg-%s.invalid
  }
  remote {
   auth = psk
   id = @gateway.vgate.invalid
  }
  children {
   tunnel {
    remote_ts = 0.0.0.0/0
   }
  }
 }
}
secrets {
%s}
`, host, id, ikeSecret(id, s))}
}
func ikeConfig(peers []Peer) string {
	var conns, keys strings.Builder
	for _, p := range peers {
		id := hex.EncodeToString([]byte(p.Name))
		keys.WriteString(ikeSecret(id, p.Key))
		fmt.Fprintf(&conns, ` vg-%s {
  version = 2
  pools = clients
  unique = replace
  encap = yes
  dpd_delay = 30s
  local {
   auth = psk
   id = @gateway.vgate.invalid
  }
  remote {
   auth = psk
   id = @vg-%s.invalid
  }
  children {
   tunnel {
    local_ts = 0.0.0.0/0
    dpd_action = clear
   }
  }
 }
`, id, id)
	}
	return "connections {\n" + conns.String() + "}\npools {\n clients {\n  addrs = 10.93.0.0/24\n  dns = 1.1.1.1\n }\n}\nsecrets {\n" + keys.String() + "}\n"
}
func ikeTraffic(ctx context.Context) (map[string][]Reading, error) {
	cmd := exec.CommandContext(ctx, "/usr/sbin/swanctl", "--list-sas", "--raw")
	raw, e := cmd.Output()
	if e != nil {
		return nil, e
	}
	return parseIKE(string(raw), time.Now().Unix())
}

var ikeChild = regexp.MustCompile(`\{name=tunnel ([^{}]+)\}`)

func ikeFields(s string) map[string]string {
	v := map[string]string{}
	for _, part := range strings.Fields(s) {
		k, t, ok := strings.Cut(part, "=")
		if ok {
			v[k] = t
		}
	}
	return v
}
func parseIKE(raw string, now int64) (map[string][]Reading, error) {
	rows := map[string][]Reading{}
	if !strings.HasSuffix(strings.TrimSpace(raw), "list-sas reply {}") {
		return nil, errStats
	}
	for _, line := range strings.Split(raw, "\n") {
		if !strings.HasPrefix(line, "list-sa event ") {
			continue
		}
		header, _, _ := strings.Cut(line, " child-sas ")
		f := ikeFields(header)
		if f["state"] != "ESTABLISHED" {
			continue
		}
		id := f["remote-id"]
		name, e := hex.DecodeString(strings.TrimSuffix(strings.TrimPrefix(id, "vg-"), ".invalid"))
		if e != nil || !username.Match(name) || id != "vg-"+hex.EncodeToString(name)+".invalid" {
			return nil, errStats
		}
		for _, match := range ikeChild.FindAllStringSubmatch(line, -1) {
			m := ikeFields(match[1])
			if m["state"] != "INSTALLED" {
				continue
			}
			up, e1 := number(m["bytes-in"])
			down, e2 := number(m["bytes-out"])
			age, e3 := number(m["install-time"])
			_, e4 := number(m["uniqueid"])
			if e1 != nil || e2 != nil || e3 != nil || e4 != nil {
				return nil, errStats
			}
			n := string(name)
			rows[n] = append(rows[n], Reading{Session: m["uniqueid"], Up: up, Down: down, Online: true, Since: now - age})
		}
	}
	return rows, nil
}
