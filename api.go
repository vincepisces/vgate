package main

import (
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"gorm.io/gorm"
	"net/http"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"time"
)

var actions = map[string]string{"install": "安装", "start": "启动", "stop": "停止", "remove": "卸载", "restart": "重启"}
var accountActions = map[string]string{"create": "创建账号", "edit": "修改账号", "toggle": "切换状态", "reset": "重置凭据", "delete": "删除账号", "export": "查看凭据"}

func (a *App) busy(id, task string) bool {
	a.tasks.Lock()
	defer a.tasks.Unlock()
	if task == "" {
		delete(a.jobs, id)
		return false
	}
	if a.jobs[id] != "" {
		return true
	}
	if a.revisions == nil {
		a.revisions = map[string]uint64{}
	}
	a.revisions[id]++
	a.jobs[id] = task
	return false
}
func (a *App) snapshot() map[string]string {
	a.tasks.Lock()
	defer a.tasks.Unlock()
	m := map[string]string{}
	for k, v := range a.jobs {
		m[k] = v
	}
	return m
}
func (a *App) progress(c *gin.Context) {
	u := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return a.demo || r.Header.Get("Origin") == "https://"+a.host }}
	ws, e := u.Upgrade(c.Writer, c.Request, nil)
	if e != nil {
		return
	}
	defer ws.Close()
	for a.authorized(c) {
		jobs := a.snapshot()
		ws.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if ws.WriteJSON(jobs) != nil || len(jobs) == 0 {
			return
		}
		time.Sleep(700 * time.Millisecond)
	}
}
func metrics() gin.H {
	h := gin.H{"OS": runtime.GOOS, "Arch": runtime.GOARCH, "CPU": runtime.NumCPU()}
	for _, line := range strings.Split(read("/etc/os-release"), "\n") {
		if strings.HasPrefix(line, "PRETTY_NAME=") {
			h["OS"] = strings.Trim(strings.TrimPrefix(line, "PRETTY_NAME="), `"`)
		}
	}
	var d syscall.Statfs_t
	if syscall.Statfs("/", &d) == nil && d.Blocks > 0 {
		h["Disk"] = 100 - float64(d.Bavail)*100/float64(d.Blocks)
		h["DiskGB"] = float64(d.Blocks) * float64(d.Bsize) / (1 << 30)
	}
	var total, free, uptime, load float64
	for _, line := range strings.Split(read("/proc/meminfo"), "\n") {
		fmt.Sscanf(line, "MemTotal: %f", &total)
		fmt.Sscanf(line, "MemAvailable: %f", &free)
	}
	if total > 0 {
		h["Ram"] = 100 - free*100/total
		h["RamGB"] = total / (1 << 20)
	}
	fmt.Sscanf(read("/proc/uptime"), "%f", &uptime)
	fmt.Sscanf(read("/proc/loadavg"), "%f", &load)
	h["Uptime"] = int64(uptime)
	h["Load"] = load
	return h
}
func (a *App) overview(c *gin.Context) {
	var accounts []Account
	var events []Event
	var subscriptions []Subscription
	if a.db.Order("id desc").Find(&subscriptions).Error != nil || a.db.Order("id desc").Find(&accounts).Error != nil || a.db.Order("id desc").Limit(200).Find(&events).Error != nil {
		fail(c, 500, "数据库读取失败")
		return
	}
	var selectable []string
	status := map[string]Runtime{}
	for _, p := range catalog {
		if subscribable(p.ID) {
			selectable = append(selectable, p.ID)
		}
		r := a.engine.Call(Request{ID: p.ID, Action: "status"})
		status[p.ID] = Runtime{State: r.State, Error: r.Error}
	}
	for i, x := range accounts {
		accounts[i].Connection = a.connection(x, status[x.Protocol].State)
	}
	c.JSON(200, gin.H{"Host": a.host, "Demo": a.demo, "Version": version, "Catalog": catalog, "Services": status, "Jobs": a.snapshot(), "Accounts": accounts, "Subscriptions": subscriptions, "Subscribable": selectable, "Events": events, "System": metrics()})
}
func (a *App) action(c *gin.Context) {
	id, op := c.Param("id"), c.Param("action")
	p := find(id)
	label := actions[op]
	if p == nil || label == "" {
		fail(c, 400, "无效操作")
		return
	}
	if a.busy(id, label) {
		fail(c, 409, "该协议有任务正在执行")
		return
	}
	if op == "remove" {
		var n int64
		if a.db.Model(&Account{}).Where("protocol = ?", id).Count(&n).Error != nil || n > 0 {
			a.busy(id, "")
			fail(c, 409, "请先删除该协议下的所有账号")
			return
		}
	}
	a.audit(label, p.Name, "开始")
	go func() {
		defer a.busy(id, "")
		r := a.engine.Call(Request{ID: id, Action: op})
		result := "成功"
		if r.Error != "" {
			result = r.Error
		}
		a.audit(label, p.Name, result)
	}()
	c.JSON(202, true)
}
func (a *App) peers(tx *gorm.DB, p *Protocol) ([]Peer, error) {
	var rows []Account
	err := tx.Where("protocol = ?", p.ID).Order("id").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	v := []Peer{}
	for _, x := range rows {
		if active(x) {
			s, e := a.secret(x)
			if e != nil {
				return nil, errors.New("凭据解密失败")
			}
			v = append(v, p.Engine.Entry(x, s))
		}
	}
	return v, nil
}
func (a *App) account(c *gin.Context) {
	op := c.Param("action")
	var v struct {
		Account
		Password string
		Count    int
	}
	if accountActions[op] == "" || c.ShouldBindJSON(&v) != nil || find(v.Protocol) == nil || !validLimits(v.Protocol, v.UploadMbps, v.DownloadMbps, v.MaxIPs) || len([]rune(v.Note)) > 100 || v.Expires < 0 || v.Quota < 0 || v.Quota > 1<<52 || v.Count < 0 || v.Count > 50 || (v.Count > 1 && (op != "create" || (v.Protocol == "openvpn" && v.AuthMode == passwordMode))) {
		fail(c, 400, "无效参数")
		return
	}
	p := find(v.Protocol)
	if a.busy(p.ID, accountActions[op]) {
		fail(c, 409, "服务忙，请稍后重试")
		return
	}
	defer a.busy(p.ID, "")
	r := a.engine.Call(Request{ID: p.ID, Action: "status"})
	if r.State != "running" && r.State != "stopped" {
		fail(c, 409, "请先安装协议并检查运行状态")
		return
	}
	var x Account
	var out any = true
	err := a.db.Transaction(func(tx *gorm.DB) error {
		for i := 1; i <= max(1, v.Count); i++ {
			if op == "create" {
				name := v.Name
				if v.Count > 1 {
					name = fmt.Sprintf("%s-%02d", v.Name, i)
				}
				if !username.MatchString(name) {
					return errors.New("账号名为 2–32 位字母、数字、点、横线或下划线，须以字母或数字开头")
				}
				x = Account{Protocol: p.ID, Name: name, Quota: v.Quota, UploadMbps: v.UploadMbps, DownloadMbps: v.DownloadMbps, MaxIPs: v.MaxIPs, Monthly: v.Monthly, Month: monthUTC(time.Now()), Enabled: true, Note: v.Note, Expires: v.Expires}
				var occupied []int
				if tx.Model(&Account{}).Where("protocol = ?", p.ID).Pluck("slot", &occupied).Error != nil {
					return errors.New("查询失败")
				}
				sort.Ints(occupied)
				x.Slot = 2
				for _, n := range occupied {
					if n == x.Slot {
						x.Slot++
					}
				}
				if x.Slot > 254 {
					return errors.New("该协议已达到 253 个账号上限")
				}
			} else if v.ID == 0 || tx.Where("protocol = ?", p.ID).First(&x, v.ID).Error != nil {
				return errors.New("账号不存在")
			}
			switch op {
			case "export":
				if !active(x) {
					return errors.New("该账号已停用、过期或用尽配额")
				}
				s, e := a.secret(x)
				if e != nil {
					return errors.New("凭据解密失败")
				}
				if p.ID == "openvpn" {
					r = a.engine.Call(Request{ID: p.ID, Action: "profile"})
				}
				cred := p.Engine.Export(x, s, a.host, r)
				if r.Error != "" || cred.Content == "" {
					return errors.New("无法导出配置，请检查服务端证书及密钥")
				}
				out = cred
				return nil
			case "toggle":
				x.Enabled = !x.Enabled
				if !x.Enabled {
					x.Checkpoints = ""
				}
			case "edit":
				x.Note = v.Note
				x.Quota, x.Monthly = v.Quota, v.Monthly
				x.UploadMbps, x.DownloadMbps, x.MaxIPs = v.UploadMbps, v.DownloadMbps, v.MaxIPs
				x.Expires = v.Expires
			}
			if p.ID == "openvpn" && (op == "create" || op == "edit" || op == "reset") {
				if err := a.setOpenVPN(tx, &x, op, v.AuthMode, v.Login, v.Password); err != nil {
					return err
				}
			} else if op == "create" || op == "reset" {
				x.Secret = a.box.Seal(nil, nil, []byte(p.Engine.Issue()), []byte(p.ID+":"+x.Name))
			}
			if op == "reset" {
				x.Checkpoints = ""
			}
			if op == "delete" {
				if tx.Where("account_id = ?", x.ID).Delete(&Daily{}).Error != nil || tx.Delete(&x).Error != nil {
					return errors.New("删除失败")
				}
			} else if tx.Save(&x).Error != nil {
				return errors.New("保存失败，请检查是否重名")
			}
		}
		peers, e := a.peers(tx, p)
		if e != nil {
			return errors.New("无法生成配置")
		}
		result := a.engine.Call(Request{ID: p.ID, Action: "sync", Peers: peers})
		if result.Error != "" {
			return errors.New(result.Error)
		}
		return nil
	})
	if err != nil {
		fail(c, 409, err.Error())
		return
	}
	target := x.Name
	if v.Count > 1 {
		target = fmt.Sprintf("%s × %d", v.Name, v.Count)
	}
	a.audit(accountActions[op], p.Name+" / "+target, "成功")
	c.JSON(200, out)
}
