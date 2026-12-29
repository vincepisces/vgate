package main

import (
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm/clause"
	"log"
	"strconv"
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
	if x.Protocol == "ikev2" || x.Protocol == "mtproxy" || isXray(x.Protocol) || isSing(x.Protocol) {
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

type Daily struct {
	AccountID uint   `gorm:"primaryKey;autoIncrement:false"`
	Day       string `gorm:"primaryKey"`
	Up, Down  int64
}

func monthUTC(t time.Time) string { return t.UTC().Format("2006-01") }
func (x Account) used() (int64, int64) {
	if x.Monthly {
		return x.MonthUp, x.MonthDown
	}
	return x.Uploaded, x.Downloaded
}
func (x Account) exhausted() bool {
	up, down := x.used()
	return x.Quota > 0 && (up >= x.Quota || down >= x.Quota-up)
}
func (a *App) history(c *gin.Context) {
	id, e := strconv.ParseUint(c.Param("id"), 10, 32)
	if e != nil || id == 0 {
		fail(c, 400, "无效账号")
		return
	}
	var days []Daily
	if a.db.Where("account_id = ? AND day >= ?", id, time.Now().UTC().AddDate(-1, 0, 0).Format(time.DateOnly)).Order("day desc").Find(&days).Error != nil {
		fail(c, 500, "无法查询用量")
		return
	}
	c.JSON(200, days)
}
func (a *App) collect(id string) error {
	var count int64
	if e := a.db.Model(&Account{}).Where("protocol = ?", id).Count(&count).Error; e != nil || count == 0 {
		return e
	}
	a.tasks.Lock()
	revision, busy := a.revisions[id], a.jobs[id] != ""
	a.tasks.Unlock()
	if busy {
		return nil
	}
	r := a.engine.Call(Request{ID: id, Action: "traffic"})
	return a.record(id, r.Traffic, time.Now(), revision)
}
func (a *App) record(id string, traffic *Traffic, now time.Time, revision uint64) error {
	sample := liveSnapshot{now, map[uint]Connection{}}
	pending := false
	err := a.db.Transaction(func(tx *gorm.DB) error {
		// The database transaction serializes account edits after this check.
		a.tasks.Lock()
		stale := a.revisions[id] != revision || a.jobs[id] != ""
		a.tasks.Unlock()
		if stale {
			traffic = nil
			return nil
		}
		var accounts []Account
		if e := tx.Where("protocol = ?", id).Find(&accounts).Error; e != nil {
			return e
		}
		for _, x := range accounts {
			before := x
			if x.Month != monthUTC(now) {
				x.Month = monthUTC(now)
				x.MonthUp, x.MonthDown = 0, 0
			}
			if traffic != nil && active(before) {
				key := a.identity(x)
				rows := traffic.Rows[key]
				if key != "" && (len(rows) > 0 || id == "openvpn" || id == "ikev2" || isXray(id) || isSing(id)) {
					conn, e := x.accumulate(traffic.Generation, rows, now.Unix())
					if e != nil {
						return e
					}
					sample.accounts[x.ID] = conn
				}
			}
			up, down := x.Uploaded-before.Uploaded, x.Downloaded-before.Downloaded
			if up > 0 || down > 0 {
				x.MonthUp += up
				x.MonthDown += down
				d := Daily{x.ID, now.UTC().Format(time.DateOnly), up, down}
				if e := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "account_id"}, {Name: "day"}}, DoUpdates: clause.Assignments(map[string]any{"up": gorm.Expr("up + ?", up), "down": gorm.Expr("down + ?", down)})}).Create(&d).Error; e != nil {
					return e
				}
			}
			if before.exhausted() != x.exhausted() {
				x.NeedsSync = true
			}
			pending = pending || x.NeedsSync
			if x.Month != before.Month || x.LastSeen != before.LastSeen || x.Checkpoints != before.Checkpoints {
				if e := tx.Model(&x).Select("Uploaded", "Downloaded", "Month", "MonthUp", "MonthDown", "LastSeen", "Checkpoints", "NeedsSync").Updates(&x).Error; e != nil {
					return e
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if traffic == nil {
		a.live.Delete(id)
	} else {
		a.live.Store(id, sample)
	}
	// Keep the pending bit across failed syncs and restarts. Never change Enabled on rollover.
	if !pending || a.busy(id, "同步配额") {
		return nil
	}
	defer a.busy(id, "")
	peers, e := a.peers(a.db, find(id))
	if e != nil {
		return e
	}
	if result := a.engine.Call(Request{ID: id, Action: "sync", Peers: peers}); result.Error != "" {
		a.audit("同步配额", id, "失败，将重试")
		return errStats
	}
	a.audit("同步配额", id, "成功")
	return a.db.Model(&Account{}).Where("protocol = ? AND needs_sync = ?", id, true).Update("needs_sync", false).Error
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
