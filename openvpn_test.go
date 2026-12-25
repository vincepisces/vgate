package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"strings"
	"testing"
	"time"
)

func TestOpenVPNClient(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	ca := &x509.Certificate{Subject: pkix.Name{CommonName: "test CA"}, SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), BasicConstraintsValid: true, IsCA: true, KeyUsage: x509.KeyUsageCertSign}
	der, err := x509.CreateCertificate(rand.Reader, ca, ca, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	public := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	private, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	secret := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: private}))
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(public)
	account := Account{AuthMode: certificateMode, Name: "test-user"}
	d := openvpn{}
	r := issueClient(string(public), secret)
	if r.Error != "" || strings.Contains(r.Client, secret) {
		t.Fatal("invalid issuance")
	}
	pair, err := tls.X509KeyPair([]byte(r.Client), []byte(r.Client))
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := leaf.Verify(x509.VerifyOptions{Roots: roots, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}); err != nil {
		t.Fatal(err)
	}
	if _, err := leaf.Verify(x509.VerifyOptions{Roots: roots}); err == nil {
		t.Fatal("client certificate valid as server")
	}
	app := newApp(t.TempDir(), "test", false)
	sql, _ := app.db.DB()
	defer sql.Close()
	account.Protocol = "openvpn"
	account.Secret = app.box.Seal(nil, nil, []byte(r.Client), []byte("openvpn:"+account.Name))
	if app.identity(account) != "cert:"+leaf.Subject.CommonName {
		t.Fatal("failed to associate issued certificate with account")
	}
	peer := d.Entry(account, r.Client)
	previous := token(24)
	users, err := render(*find("openvpn"), []Peer{peer, d.Entry(Account{Name: account.Name}, previous)})
	if err != nil {
		t.Fatal(err)
	}
	fp := strings.ToUpper(digest(string(leaf.Raw)))
	fp = fp[:2] + ":" + fp[2:]
	if !verifyOpenVPN("\n\n", fp, users) || !verifyOpenVPN(account.Name+"\n"+previous+"\n", "", users) {
		t.Fatal("mixed credentials not accepted")
	}
	for _, v := range [][3]string{{"\n\n", "", users}, {"\n\n", fp, ""}, {"\n\n", digest("another client"), users}, {"\n\n", "invalid", users}, {account.Name + "\n" + previous + "\n", fp, users}, {account.Name + "\n\n", "", users}, {"", fp, users}} {
		if verifyOpenVPN(v[0], v[1], v[2]) {
			t.Fatal("invalid authentication accepted")
		}
	}
	if handle(Request{ID: "wireguard", Action: "issue"}).Error == "" || issueClient(string(public), "").Error == "" {
		t.Fatal("invalid issuance accepted")
	}
}

func TestOpenVPNTransports(t *testing.T) {
	const expected = "client\ndev tun\nproto udp4\nremote vpn.example.org 1194\nresolv-retry infinite\n"
	for _, mode := range []string{certificateMode, passwordMode, ""} {
		secret := "password"
		if mode == certificateMode {
			secret = clientPEM(random(32), random(32))
		}
		c := (openvpn{}).Export(Account{Name: "sample", AuthMode: mode}, secret, "vpn.example.org", Runtime{Public: "test-ca", TLSCrypt: "# OpenVPN key\n" + demoTLSCrypt() + "\n"})
		if strings.Count(c.Content, "\nauth SHA512\n") != 1 || !strings.Contains(c.Content, "<tls-crypt>\n"+demoTLSCrypt()+"\n</tls-crypt>\n") {
			t.Fatal("missing TLS settings")
		}
		for _, bad := range []string{"", demoTLSCrypt() + "\nremote other", strings.Replace(demoTLSCrypt(), "00", "zz", 1)} {
			if (openvpn{}).Export(Account{AuthMode: mode}, secret, "vpn.example.org", Runtime{Public: "test-ca", TLSCrypt: bad}) != (Credential{}) {
				t.Fatal("exported invalid key")
			}
		}
		if !strings.HasPrefix(c.Content, expected) || !strings.Contains(c.Content, "<ca>\ntest-ca\n</ca>") || strings.Count(c.Content, "\nremote ") != 1 || strings.Count(c.Content, "\nproto ") != 1 {
			t.Fatalf("invalid transport settings for mode %q", mode)
		}
		options, _, _ := strings.Cut(c.Content, "<ca>")
		if strings.Contains(options, "tcp") || strings.Contains(options, "1195") {
			t.Fatalf("unexpected fallback for mode %q", mode)
		}
	}
}

func TestOpenVPNPortConflicts(t *testing.T) {
	p := *find("openvpn")
	if p.Transport != "UDP" || p.Port != 1194 || p.Network != "10.92.0.0/24" {
		t.Fatal("unexpected OpenVPN catalog settings")
	}
	udp, err := net.ListenPacket("udp4", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer udp.Close()
	p.Port = udp.LocalAddr().(*net.UDPAddr).Port
	if portAvailable(p) {
		t.Fatal("UDP conflict not detected")
	}
	tcp, err := net.Listen("tcp4", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer tcp.Close()
	p.Port = tcp.Addr().(*net.TCPAddr).Port
	probe, err := net.ListenPacket("udp4", tcp.Addr().String())
	if err != nil {
		t.Skip("TCP test port already occupied on UDP")
	}
	probe.Close()
	if !portAvailable(p) {
		t.Fatal("TCP listener should not block UDP installation")
	}
}
