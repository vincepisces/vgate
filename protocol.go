package main

import (
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"regexp"
	"time"
)

// Protocols own the credential format, server-side entry and client export.
// Installation is limited to a matching, embedded script, never a user command.
type Protocol struct {
	ID, Name, Kind, Description, Transport string
	Port                                   int
	Network                                string
	Engine                                 Driver `json:"-"`
}
type Driver interface {
	Issue() string
	Entry(Account, string) Peer
	Export(Account, string, string, Runtime) Credential
	Valid(Peer) bool
}
type Credential struct{ Filename, Content, Username, Password string }
type Peer struct {
	Name, Key string
	Slot      int
	Expires   int64
}
type Runtime struct {
	State, Public, Error string
	Traffic              *Traffic `json:",omitempty"`
	Client               string   `json:",omitempty"`
	TLSCrypt             string   `json:",omitempty"`
}

var catalog = []Protocol{
	{"wireguard", "WireGuard", "VPN 隧道", "轻量高效，适合手机和电脑日常连接。", "UDP", 51820, "10.91.0.0/24", wireguard{}},
	{"openvpn", "OpenVPN", "VPN 隧道", "支持证书免密连接或用户名和密码登录。", "UDP", 1194, "10.92.0.0/24", openvpn{}},
	{"mtproxy", "MTProxy", "专用代理", "通过专属链接为 Telegram 配置代理。", "TCP", 8443, "", mtproxy{}},
	{"vless", "VLESS", "Xray 代理", "使用 UUID 认证，支持 WebSocket + TLS。", "WSS", 443, "", xray("vless")},
	{"vmess", "VMess", "Xray 代理", "兼容 V2Ray 客户端，使用 VMess AEAD。", "WSS", 443, "", xray("vmess")},
	{"trojan", "Trojan", "Xray 代理", "使用独立随机密码，支持 WebSocket + TLS。", "WSS", 443, "", xray("trojan")},
}

func find(id string) *Protocol {
	for i := range catalog {
		if catalog[i].ID == id {
			return &catalog[i]
		}
	}
	return nil
}

var username = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{1,31}$`)

func random(n int) []byte {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return b
}
func token(n int) string     { return base64.RawURLEncoding.EncodeToString(random(n)) }
func digest(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
func active(a Account) bool {
	return a.Enabled && !a.exhausted() && (a.Expires == 0 || a.Expires > time.Now().Unix())
}

type wireguard struct{}

func (wireguard) Issue() string {
	b := random(32)
	b[0] &= 248
	b[31] = (b[31] & 127) | 64
	return base64.StdEncoding.EncodeToString(b)
}
func (wireguard) Entry(a Account, s string) Peer {
	b, _ := base64.StdEncoding.DecodeString(s)
	priv, err := ecdh.X25519().NewPrivateKey(b)
	if err != nil {
		return Peer{}
	}
	return Peer{a.Name, base64.StdEncoding.EncodeToString(priv.PublicKey().Bytes()), a.Slot, a.Expires}
}
func (wireguard) Valid(p Peer) bool {
	b, e := base64.StdEncoding.Strict().DecodeString(p.Key)
	return e == nil && len(b) == 32 && len(p.Key) == 44 && p.Slot >= 2 && p.Slot <= 254
}
func (wireguard) Export(a Account, s, host string, r Runtime) Credential {
	return Credential{Filename: a.Name + ".conf", Content: fmt.Sprintf(`[Interface]
PrivateKey = %s
Address = 10.91.0.%d/32
DNS = 1.1.1.1

[Peer]
PublicKey = %s
Endpoint = %s:51820
AllowedIPs = 0.0.0.0/0
PersistentKeepalive = 25
`, s, a.Slot, r.Public, host)}
}

type mtproxy struct{}

func (mtproxy) Issue() string                  { return hex.EncodeToString(random(16)) }
func (mtproxy) Entry(a Account, s string) Peer { return Peer{a.Name, s, 0, a.Expires} }
func (mtproxy) Valid(p Peer) bool {
	_, err := hex.DecodeString(p.Key)
	return len(p.Key) == 32 && err == nil
}
func (mtproxy) Export(a Account, s, host string, r Runtime) Credential {
	return Credential{Content: "tg://proxy?server=" + host + "&port=8443&secret=dd" + s}
}
