package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

const statusV3 = `TITLE	OpenVPN
TIME	time	1000
HEADER	CLIENT_LIST	Common Name	Real Address	Virtual Address	Virtual IPv6 Address	Bytes Received	Bytes Sent	Connected Since	Connected Since (time_t)	Username	Client ID	Peer ID	Data Channel Cipher
CLIENT_LIST	vgate-sample	192.0.2.1:1234	10.92.0.2		110	850	time	910	UNDEF	1	0	AES-256-GCM
CLIENT_LIST	UNDEF	192.0.2.2:2345	10.92.0.3		230	456	time	920	vgate-sample	2	1	AES-256-GCM
CLIENT_LIST	UNDEF	192.0.2.3:3456			450	240	time	922	waiting	3	2	UNDEF
HEADER	ROUTING_TABLE	Virtual Address	Common Name
END
`

func TestStatusV3(t *testing.T) {
	rows, e := parseOpenVPN(statusV3, 1001)
	if e != nil || len(rows) != 2 || rows["cert:vgate-sample"][0].Up != 110 || rows["user:vgate-sample"][0].Down != 456 {
		t.Fatal("certificate/login collision or incomplete handshake counted")
	}
	for _, raw := range []string{strings.TrimSuffix(statusV3, "END\n"), strings.Replace(statusV3, "Bytes Sent", "Other", 1), strings.Replace(statusV3, "110", "-1", 1), strings.Replace(statusV3, "1000", "980", 1)} {
		if _, e := parseOpenVPN(raw, 1001); e == nil {
			t.Fatal("accepted incomplete, invalid or stale status")
		}
	}
}
func TestOtherTraffic(t *testing.T) {
	wg, e := parseWireGuard("a\t11\t15\nb\t7\t12\n", "b\t819\na\t820\n", 1000)
	if e != nil || !wg["a"][0].Online || wg["b"][0].Online || wg["a"][0].Up != 11 || wg["b"][0].Down != 12 {
		t.Fatal("handshake or direction mismatch")
	}
	if _, e := parseWireGuard("a\t1\t2\n", "", 1000); e == nil {
		t.Fatal("accepted missing handshake row")
	}
	const metrics = `# HELP mtprotoproxy_user_connects_curr current user connects
mtprotoproxy_user_connects_curr{user="example"} 2
mtprotoproxy_user_octets_from{user="example"} 555
mtprotoproxy_user_octets_to{user="example"} 4444
`
	mt, e := parseProxy(metrics)
	if e != nil || !mt["example"][0].Online || mt["example"][0].Up != 555 || mt["example"][0].Down != 4444 {
		t.Fatal("proxy metrics mismatch")
	}
	if _, e := parseProxy(strings.Replace(metrics, "octets_from", "other", 1)); e == nil {
		t.Fatal("accepted missing byte counter")
	}
}
func TestSessionChanges(t *testing.T) {
	var x Account
	first := Reading{Session: "first", Up: 50, Down: 200, Online: true, Since: 90}
	second := Reading{Session: "second", Up: 15, Down: 10, Online: true, Since: 95}
	add := func(gen string, up, down int64, rs ...Reading) Connection {
		c, e := x.accumulate(gen, rs, 100)
		if e != nil || x.Uploaded != up || x.Downloaded != down {
			t.Fatalf("totals = %d/%d, %v", x.Uploaded, x.Downloaded, e)
		}
		return c
	}
	if c := add("a", 65, 210, second, first); c.State != "online" || c.Since != 90 {
		t.Fatal(c)
	}
	add("a", 65, 210, first, second)
	first.Up = 2
	first.Down = 201
	add("a", 67, 211, first)
	add("b", 69, 412, first)
	if c := add("b", 69, 412); c.State != "offline" || x.LastSeen != 100 {
		t.Fatal(c)
	}
}

type sampleEngine struct{ sample *Traffic }

func (s *sampleEngine) Call(q Request) Runtime { return Runtime{State: "running", Traffic: s.sample} }
func TestCollectAndResume(t *testing.T) {
	dir := t.TempDir()
	engine := &sampleEngine{&Traffic{Generation: "daemon-generation", Rows: map[string][]Reading{"user:test-login": {{Session: "first", Online: true, Up: 84, Down: 500}}}}}
	start := func() *App { a := newApp(dir, "test", false); a.engine = engine; return a }
	closeDB := func(a *App) { sql, _ := a.db.DB(); sql.Close() }
	a := start()
	x := Account{Protocol: "openvpn", Name: "vpn-test", AuthMode: passwordMode, Login: "test-login", Enabled: true, Secret: random(32)}
	if e := a.db.Create(&x).Error; e != nil {
		t.Fatal(e)
	}
	check := func(want string, up int64) {
		t.Helper()
		if e := a.collect(x.Protocol); e != nil {
			t.Fatal(e)
		}
		var y Account
		if e := a.db.First(&y, x.ID).Error; e != nil {
			t.Fatal(e)
		}
		if a.connection(y, "running").State != want || y.Uploaded != up || y.Downloaded != 500 || y.LastSeen == 0 {
			t.Fatal("unexpected connection or totals", want, y.Uploaded, y.Downloaded)
		}
		b, _ := json.Marshal(y)
		if strings.Contains(string(b), "daemon-generation") || strings.Contains(string(b), "Checkpoints") {
			t.Fatal("leaked checkpoints")
		}
	}
	check("online", 84)
	closeDB(a)
	a = start()
	defer closeDB(a)
	check("online", 84)
	engine.sample.Rows["user:test-login"][0].Up = 88
	check("online", 88)
	a.live.Store(x.Protocol, liveSnapshot{time.Now().Add(-time.Minute), map[uint]Connection{x.ID: {State: "online"}}})
	if a.connection(x, "running").State != "unknown" {
		t.Fatal("stale snapshot")
	}
	prev := engine.sample
	engine.sample = nil
	check("unknown", 88)
	engine.sample = prev
	check("online", 88)
	engine.sample.Rows = nil
	check("offline", 88)
}
