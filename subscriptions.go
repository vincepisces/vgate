package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/goccy/go-yaml"
	"gorm.io/gorm"
	"strings"
	"time"
)

type Subscription struct {
	ID       uint   `gorm:"primaryKey"`
	Name     string `gorm:"uniqueIndex"`
	Accounts []uint `gorm:"serializer:json"`
	Enabled  bool
	Expires  int64
	Hash     string `json:"-" gorm:"uniqueIndex"`
	Secret   []byte `json:"-"`
}

func subscribable(id string) bool { return isXray(id) || (isSing(id) && !sing(id).local()) }
func (a *App) subscription(c *gin.Context) {
	op := c.Param("action")
	label := map[string]string{"create": "创建订阅", "edit": "编辑订阅", "link": "查看订阅链接", "reset": "重置订阅链接", "toggle": "切换订阅状态", "delete": "删除订阅"}[op]
	var v, s Subscription
	if label == "" || c.ShouldBindJSON(&v) != nil {
		fail(c, 400, "无效参数")
		return
	}
	var out any = true
	err := a.db.Transaction(func(tx *gorm.DB) error {
		if op != "create" && (v.ID == 0 || tx.First(&s, v.ID).Error != nil) {
			return errors.New("订阅不存在")
		}
		if op == "create" || op == "edit" {
			v.Name = strings.TrimSpace(v.Name)
			if v.Name == "" || len([]rune(v.Name)) > 48 || v.Expires < 0 || len(v.Accounts) == 0 || len(v.Accounts) > 128 {
				return errors.New("请填写订阅名称并选择 1–128 个账号")
			}
			var rows []Account
			if tx.Where("id IN ?", v.Accounts).Find(&rows).Error != nil || len(rows) != len(v.Accounts) {
				return errors.New("关联账号重复或不存在")
			}
			for _, x := range rows {
				if !subscribable(x.Protocol) {
					return errors.New("该协议不支持订阅")
				}
			}
			s.Name, s.Expires, s.Accounts = v.Name, v.Expires, v.Accounts
		}
		switch op {
		case "delete":
			if tx.Delete(&s).Error != nil {
				return errors.New("删除失败")
			}
			return nil
		case "link":
			raw, e := a.box.Open(nil, nil, s.Secret, []byte("subscription:"+s.Hash))
			if e != nil || digest(string(raw)) != s.Hash {
				return errors.New("请重置订阅链接")
			}
			out = gin.H{"Path": "/sub/" + string(raw)}
			return nil
		case "toggle":
			s.Enabled = !s.Enabled
		case "create", "reset":
			if op == "create" {
				s.Enabled = true
			}
			raw := token(32)
			s.Hash = digest(raw)
			s.Secret = a.box.Seal(nil, nil, []byte(raw), []byte("subscription:"+s.Hash))
		}
		if tx.Save(&s).Error != nil {
			return errors.New("保存失败，请检查订阅名称是否重复")
		}
		return nil
	})
	if err != nil {
		fail(c, 409, err.Error())
		return
	}
	a.audit(label, s.Name, "成功")
	c.JSON(200, out)
}

type node map[string]any

func proxyNode(x Account, key, host, server string) (node, node, string) {
	p := find(x.Protocol)
	name := p.Name + " / " + x.Name
	clash := node{"name": name, "type": p.ID, "server": host, "port": p.Port}
	box := node{"tag": name, "type": p.ID, "server": host, "server_port": p.Port}
	if d, ok := p.Engine.(sing); ok {
		return d.nodes(x, key, host, server, clash, box)
	}
	path := xray(p.ID).path()
	clash["network"] = "ws"
	clash["ws-opts"] = node{"path": path, "headers": node{"Host": host}}
	clash["tls"] = true
	clash["servername"] = host
	box["tls"] = node{"enabled": true, "server_name": host, "alpn": []string{"http/1.1"}}
	box["transport"] = node{"type": "ws", "path": path, "headers": node{"Host": host}}
	if p.ID == "trojan" {
		clash["sni"] = host
		clash["password"], box["password"] = key, key
	} else {
		clash["uuid"], box["uuid"] = key, key
	}
	if p.ID == "vmess" {
		clash["alterId"] = 0
		clash["cipher"] = "auto"
		box["security"] = "auto"
	}
	x.Name = name
	return clash, box, p.Engine.Export(x, key, host, Runtime{}).Content
}
func (a *App) subscribe(c *gin.Context) {
	raw := c.Param("token")
	var s Subscription
	var rows []Account
	if len(raw) != 43 || a.db.Where("hash = ? AND enabled = ?", digest(raw), true).First(&s).Error != nil || (s.Expires != 0 && s.Expires <= time.Now().Unix()) || a.db.Where("id IN ?", s.Accounts).Order("id").Find(&rows).Error != nil {
		c.Status(404)
		return
	}
	format := c.Query("format")
	if format == "" || format == "auto" {
		ua := strings.ToLower(c.Request.UserAgent())
		switch {
		case strings.Contains(ua, "mihomo"), strings.Contains(ua, "clash"):
			format = "clash"
		case strings.Contains(ua, "sing-box"), strings.Contains(ua, "singbox"):
			format = "sing-box"
		default:
			format = "base64"
		}
	}
	var proxies, outbounds []node
	var links, names []string
	var up, down, total int64
	unlimited := false
	server := ""
	for _, x := range rows {
		if !subscribable(x.Protocol) || !x.Enabled || (x.Expires != 0 && x.Expires <= time.Now().Unix()) {
			continue
		}
		u, d := x.used()
		up += u
		down += d
		total += x.Quota
		unlimited = unlimited || x.Quota == 0
		if !active(x) {
			continue
		}
		key, err := a.secret(x)
		if err != nil {
			c.Status(500)
			return
		}
		if x.Protocol == "ss2022" && server == "" {
			server = a.engine.Call(Request{ID: x.Protocol, Action: "status"}).Public
		}
		proxy, outbound, link := proxyNode(x, key, a.host, server)
		if link == "" {
			c.Status(500)
			return
		}
		proxies = append(proxies, proxy)
		outbounds = append(outbounds, outbound)
		names = append(names, proxy["name"].(string))
		links = append(links, link)

	}
	if len(links) == 0 {
		c.Status(404)
		return
	}
	var data []byte
	var err error
	mime := "text/plain; charset=utf-8"
	ext := "txt"
	switch format {
	case "clash", "mihomo":
		ext = "yaml"
		mime = "application/yaml"
		data, err = yaml.Marshal(node{"proxies": proxies, "proxy-groups": []node{{"type": "select", "name": "VGATE", "proxies": names}}, "rules": []string{"MATCH,VGATE"}})
	case "sing-box":
		ext = "json"
		mime = "application/json"
		data, err = json.MarshalIndent(node{"outbounds": append([]node{{"type": "selector", "tag": "VGATE", "outbounds": names}}, outbounds...), "route": node{"final": "VGATE"}}, "", "  ")
	case "uri", "base64":
		data = []byte(strings.Join(links, "\n"))
		if format == "base64" {
			data = []byte(base64.StdEncoding.EncodeToString(data))
		}
	default:
		c.Status(400)
		return
	}
	if err != nil {
		c.Status(500)
		return
	}
	if unlimited {
		total = 0
	}
	c.Header("Subscription-Userinfo", fmt.Sprintf("upload=%d; download=%d; total=%d; expire=%d", up, down, total, s.Expires))
	c.Header("Content-Disposition", "attachment; filename=vgate."+ext)
	c.Data(200, mime, data)
}
