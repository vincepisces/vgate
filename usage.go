package main

import (
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"log"
	"time"

	"gorm.io/gorm"
)

type Connection struct {
	State string
	Since int64
}
type liveSnapshot struct {
	at       time.Time
	accounts map[uint]Connection
}
type counter struct{ Up, Down int64 }

func (a *App) identity(x Account) string {
	if x.Protocol == "mtproxy" || isXray(x.Protocol) {
		return x.Name
	}
	if x.Protocol == "openvpn" && x.AuthMode != certificateMode {
		return "user:" + x.loginName()
	}
	s, e := a.secret(x)
	if e != nil {
		return ""
	}
	if x.Protocol == "wireguard" {
		return (wireguard{}).Entry(x, s).Key
	}
	block, _ := pem.Decode([]byte(s))
	if block == nil {
		return ""
	}
	cert, e := x509.ParseCertificate(block.Bytes)
	if e != nil {
		return ""
	}
	return "cert:" + cert.Subject.CommonName
}

func delta(n, old int64) int64 {
	if n < old {
		return n
	}
	return n - old
}

// Persist absolute checkpoints and totals together, so web/agent restarts
// cannot bill a live session twice. A new daemon has fresh counters.
func (x *Account) accumulate(gen string, rows []Reading, now int64) (Connection, error) {
	conn := Connection{State: "offline"}
	recentTraffic := isXray(x.Protocol)
	prev := map[string]counter{}
	next := map[string]counter{}
	if x.Checkpoints != "" {
		if e := json.Unmarshal([]byte(x.Checkpoints), &prev); e != nil {
			return conn, e
		}
	}
	for _, r := range rows {
		id := gen + ":" + r.Session
		if _, dup := next[id]; dup {
			return conn, errStats
		}
		old := prev[id]
		next[id] = counter{r.Up, r.Down}
		up, down := delta(r.Up, old.Up), delta(r.Down, old.Down)
		x.Uploaded += up
		x.Downloaded += down
		if recentTraffic && (up > 0 || down > 0) {
			x.LastSeen = now
		}
		if r.Online {
			conn.State = "online"
			if conn.Since == 0 || r.Since < conn.Since {
				conn.Since = r.Since
			}
		}
		if r.Handshake > 0 {
			x.LastSeen = max(x.LastSeen, r.Handshake)
		} else if r.Online {
			x.LastSeen = now
		}
	}
	if recentTraffic && len(rows) > 0 && x.LastSeen > 0 && now >= x.LastSeen && now-x.LastSeen < 180 {
		conn.State = "online"
	}
	x.Checkpoints = ""
	if len(next) > 0 {
		raw, e := json.Marshal(next)
		if e != nil {
			return conn, e
		}
		x.Checkpoints = string(raw)
	}
	return conn, nil
}

func (a *App) collect(id string) error {
	var accounts []Account
	if err := a.db.Where("protocol = ? AND enabled = ?", id, true).Find(&accounts).Error; err != nil {
		return err
	}
	if len(accounts) == 0 {
		return nil
	}
	r := a.engine.Call(Request{ID: id, Action: "traffic"})
	if r.Traffic == nil {
		a.live.Delete(id)
		return nil
	}
	sample := liveSnapshot{time.Now(), map[uint]Connection{}}
	err := a.db.Transaction(func(tx *gorm.DB) error {
		for _, x := range accounts {
			if !active(x) {
				continue
			}
			var readings []Reading
			if id != "openvpn" || len(r.Traffic.Rows) > 0 {
				key := a.identity(x)
				if key == "" {
					continue
				}
				readings = r.Traffic.Rows[key]
				if len(readings) == 0 && id != "openvpn" && !isXray(id) {
					continue
				}
			}
			before := x
			c, e := x.accumulate(r.Traffic.Generation, readings, sample.at.Unix())
			if e != nil {
				return e
			}
			if x.LastSeen != before.LastSeen || x.Checkpoints != before.Checkpoints {
				// Skip an account deleted, disabled or re-keyed while collecting.
				res := tx.Model(&Account{}).Where("id = ? AND enabled = ? AND secret = ?", x.ID, true, x.Secret).Select("Uploaded", "Downloaded", "LastSeen", "Checkpoints").Updates(&x)
				if res.Error != nil {
					return res.Error
				}
				if res.RowsAffected == 0 {
					continue
				}
			}
			sample.accounts[x.ID] = c
		}
		return nil
	})
	if err == nil {
		a.live.Store(id, sample)
	}
	return err
}
func (a *App) watchTraffic(id string) {
	for {
		if e := a.collect(id); e != nil {
			log.Printf("traffic collection failed: %s", id)
		}
		time.Sleep(5 * time.Second)
	}
}
func (a *App) connection(x Account, state string) Connection {
	if !active(x) || state == "stopped" || state == "absent" || a.demo {
		return Connection{State: "offline"}
	}
	if s, ok := a.live.Load(x.Protocol); ok && state == "running" {
		sample := s.(liveSnapshot)
		if time.Since(sample.at) < 15*time.Second {
			if c, ok := sample.accounts[x.ID]; ok {
				return c
			}
		}
	}
	return Connection{State: "unknown"}
}
