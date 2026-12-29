package main

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/subtle"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

const (
	certificateMode = "certificate"
	passwordMode    = "password"
)

// The agent signs only newly generated client keys, never a caller-supplied CSR.
func issueClient(certPEM, keyPEM string) Runtime {
	bad := Runtime{Error: "无法签发 OpenVPN 客户端证书，请检查 CA 证书与密钥"}
	cert, _ := pem.Decode([]byte(certPEM))
	key, _ := pem.Decode([]byte(keyPEM))
	if cert == nil || key == nil {
		return bad
	}
	ca, err := x509.ParseCertificate(cert.Bytes)
	now := time.Now()
	if err != nil || !ca.IsCA || now.Before(ca.NotBefore) || !now.Before(ca.NotAfter) {
		return bad
	}
	var signer crypto.Signer
	if key.Type == "RSA PRIVATE KEY" {
		signer, err = x509.ParsePKCS1PrivateKey(key.Bytes)
	} else {
		var parsed any
		parsed, err = x509.ParsePKCS8PrivateKey(key.Bytes)
		signer, _ = parsed.(crypto.Signer)
	}
	if err != nil || signer == nil {
		return bad
	}
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return bad
	}
	template := &x509.Certificate{
		SerialNumber: new(big.Int).SetBytes(random(16)), Subject: pkix.Name{CommonName: "vgate-" + token(18)},
		NotBefore: now.Add(-5 * time.Minute), NotAfter: ca.NotAfter,
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, ca, priv.Public(), signer)
	if err != nil {
		return bad
	}
	k, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return bad
	}
	return Runtime{Client: clientPEM(der, k)}
}

func clientPEM(der, k []byte) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})) +
		string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: k}))
}

func (x Account) loginName() string {
	if x.AuthMode == "" { // v0.1 password accounts
		return x.Name
	}
	return x.Login
}

var printablePassword = regexp.MustCompile(`^[\x20-\x7e]{8,72}$`)

func (a *App) setOpenVPN(tx *gorm.DB, x *Account, op, mode, login, password string) error {
	if op == "edit" && mode == "" && login == "" && password == "" {
		return nil
	}
	if op == "create" && mode == "" {
		mode = certificateMode
	}
	if op == "reset" {
		mode = certificateMode
		login, password = "", ""
		if x.AuthMode != certificateMode {
			mode, login, password = passwordMode, x.loginName(), (openvpn{}).Issue()
		}
	}
	var secret string
	switch mode {
	case certificateMode:
		if login != "" || password != "" {
			return errors.New("证书模式不需要用户名或密码")
		}
		if op == "edit" && x.AuthMode == mode {
			return nil
		}
		r := a.engine.Call(Request{ID: "openvpn", Action: "issue"})
		if r.Error != "" || r.Client == "" {
			return errors.New("无法签发 OpenVPN 客户端证书，请检查协议服务")
		}
		secret = r.Client
		x.PasswordHash = nil
	case passwordMode:
		if !username.MatchString(login) {
			return errors.New("用户名为 2–32 位字母、数字、点、横线或下划线，须以字母或数字开头")
		}
		var n int64
		if tx.Model(&Account{}).Where(`protocol = 'openvpn' AND id <> ? AND ((auth_mode = 'password' AND login = ?) OR (COALESCE(auth_mode,'') = '' AND name = ?))`, x.ID, login, login).Count(&n).Error != nil {
			return errors.New("查询用户名失败")
		}
		if n != 0 {
			return errors.New("OpenVPN 用户名已被使用")
		}
		if op == "edit" && x.AuthMode != certificateMode && login == x.loginName() && password == "" {
			return nil
		}
		if !printablePassword.MatchString(password) || strings.TrimSpace(password) != password {
			return errors.New("请输入 8–72 位可打印英文字符、数字或符号，首尾不能有空格")
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return errors.New("密码保存失败")
		}
		x.PasswordHash = hash
		secret = password
	default:
		return errors.New("请选择 OpenVPN 认证方式")
	}
	x.AuthMode, x.Login = mode, login
	x.Secret = a.box.Seal(nil, nil, []byte(secret), []byte(x.Protocol+":"+x.Name))
	return nil
}

type openvpn struct{}

func (openvpn) Issue() string { return token(24) }
func (openvpn) Entry(a Account, s string) Peer {
	switch a.AuthMode {
	case certificateMode:
		cert, _ := pem.Decode([]byte(s))
		if cert == nil || cert.Type != "CERTIFICATE" {
			return Peer{}
		}
		return Peer{Name: a.Name, Key: "cert:" + digest(string(cert.Bytes)), Expires: a.Expires}
	case passwordMode:
		return Peer{Name: a.Login, Key: string(a.PasswordHash), Expires: a.Expires}
	case "":
		return Peer{Name: a.Name, Key: digest(s), Expires: a.Expires}
	default:
		return Peer{}
	}
}

var vpnKey = regexp.MustCompile(`^(?:cert:)?[a-f0-9]{64}$|^\$2a\$10\$[./A-Za-z0-9]{53}$`)

// Accept only the format emitted by OpenVPN --genkey secret, never extra directives.
var staticKey = regexp.MustCompile(`\A(?:#[^\r\n]*\n)*(-----BEGIN OpenVPN Static key V1-----\n(?:[0-9a-fA-F]{32}\n){16}-----END OpenVPN Static key V1-----)\n?\z`)

func demoTLSCrypt() string {
	return "-----BEGIN OpenVPN Static key V1-----\n" + strings.Repeat(strings.Repeat("0", 32)+"\n", 16) + "-----END OpenVPN Static key V1-----"
}

func (openvpn) Valid(p Peer) bool { return vpnKey.MatchString(p.Key) }
func (openvpn) Export(a Account, s, host string, r Runtime) Credential {
	tc := staticKey.FindStringSubmatch(r.TLSCrypt)
	if len(tc) != 2 || r.Public == "" || r.Error != "" {
		return Credential{}
	}
	c := Credential{Filename: a.Name + ".ovpn"}
	c.Content = fmt.Sprintf(`client
dev tun
proto udp4
remote %s 1194
resolv-retry infinite
nobind
persist-tun
remote-cert-tls server
tls-version-min 1.2
auth SHA512
verb 3
<ca>
%s
</ca>
<tls-crypt>
%s
</tls-crypt>
`, host, r.Public, tc[1])
	if a.AuthMode == certificateMode {
		cert, key := pem.Decode([]byte(s))
		if cert == nil {
			return Credential{}
		}
		c.Content += fmt.Sprintf("<cert>\n%s</cert>\n<key>\n%s</key>\n", pem.EncodeToMemory(cert), key)
	} else {
		c.Username, c.Password = a.loginName(), s
		c.Content += "auth-user-pass\nauth-nocache\n"
	}
	return c
}

func verify(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	return verifyOpenVPN(string(data), os.Getenv("tls_digest_sha256_0"), read(base+"openvpn/users"))
}

// OpenVPN validates the certificate chain before supplying the leaf fingerprint.
// A missing password is accepted only for a listed, verified client certificate.
func verifyOpenVPN(data, fingerprint, users string) bool {
	lines := strings.Split(strings.TrimSuffix(data, "\n"), "\n")
	if len(lines) != 2 {
		return false
	}
	name, password := lines[0], lines[1]
	if fingerprint != "" {
		if name != "" || password != "" {
			return false
		}
		want := "cert:" + strings.ToLower(strings.ReplaceAll(fingerprint, ":", ""))
		if !vpnKey.MatchString(want) {
			return false
		}
		for _, line := range strings.Split(users, "\n") {
			f := strings.Fields(line)
			if len(f) == 2 && f[1] == want {
				return true
			}
		}
		return false
	}
	if !username.MatchString(name) || password == "" || len(password) > 72 {
		return false
	}
	for _, line := range strings.Split(users, "\n") {
		f := strings.Fields(line)
		if len(f) != 2 || f[0] != name || strings.HasPrefix(f[1], "cert:") {
			continue
		}
		if strings.HasPrefix(f[1], "$2a$") {
			return bcrypt.CompareHashAndPassword([]byte(f[1]), []byte(password)) == nil
		}
		return subtle.ConstantTimeCompare([]byte(digest(password)), []byte(f[1])) == 1
	}
	return false
}
