package main

import (
	"crypto/aes"
	"crypto/cipher"
	"embed"
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/ncruces/go-sqlite3/gormlite"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

//go:embed dist
var web embed.FS

const version = "0.5.0"

type Account struct {
	ID                               uint   `gorm:"primaryKey"`
	Name                             string `gorm:"uniqueIndex:idx_name"`
	Protocol                         string `gorm:"uniqueIndex:idx_name"`
	Secret                           []byte `json:"-"`
	AuthMode                         string
	Login                            string
	PasswordHash                     []byte `json:"-"`
	Slot                             int
	Enabled                          bool
	Expires                          int64
	Note                             string
	CreatedAt                        time.Time
	Uploaded, Downloaded, LastSeen   int64
	Quota, MonthUp, MonthDown        int64
	UploadMbps, DownloadMbps, MaxIPs int
	Monthly                          bool
	Month                            string
	NeedsSync                        bool       `json:"-"`
	Checkpoints                      string     `json:"-"`
	Connection                       Connection `gorm:"-"`
}
type Event struct {
	ID                     uint
	Action, Target, Result string
	CreatedAt              time.Time
}
type Admin struct {
	ID   uint
	Hash []byte
}
type App struct {
	db         *gorm.DB
	box        cipher.AEAD
	dir, host  string
	demo       bool
	engine     Engine
	passwordMu sync.Mutex
	auth       sync.Mutex
	sessions   map[string]time.Time
	attempts   map[string][]time.Time
	live       sync.Map
	tasks      sync.Mutex
	jobs       map[string]string
	revisions  map[string]uint64
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
func main() {
	syscall.Umask(0077)
	if len(os.Args) == 2 && (os.Args[1] == "upgrade-openvpn" || os.Args[1] == "upgrade-services") {
		if os.Geteuid() != 0 {
			log.Fatal("upgrade requires root")
		}
		must(run("openvpn", "upgrade"))
		if os.Args[1] == "upgrade-services" {
			must(run("mtproxy", "upgrade"))
		}
		return
	}
	if len(os.Args) == 3 && os.Args[1] == "verify" {
		if !verify(os.Args[2]) {
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "agent" {
		runAgent()
		return
	}
	demo := os.Getenv("VGATE_DEMO") == "1"
	dir, host := os.Getenv("VGATE_DATA"), os.Getenv("VGATE_HOST")
	if demo {
		dir = ".vgate-demo"
		host = "localhost"
	} else if dir == "" || host == "" {
		log.Fatal("set VGATE_DATA and VGATE_HOST or use VGATE_DEMO=1")
	}
	a := newApp(dir, host, demo)
	if len(os.Args) > 1 && os.Args[1] == "reset-password" {
		a.reset()
		return
	}
	gin.SetMode(gin.ReleaseMode)
	addr := "127.0.0.1:8787"
	if demo {
		addr = "127.0.0.1:8788"
	}
	if !demo {
		for _, p := range catalog {
			go a.watchTraffic(p.ID)
		}
	}
	log.Println("vgate", version, addr)
	s := &http.Server{Addr: addr, Handler: a.router(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second, WriteTimeout: 90 * time.Second}
	must(s.ListenAndServe())
}
func newApp(dir, host string, demo bool) *App {
	must(os.MkdirAll(dir, 0700))
	file := filepath.Join(dir, "vgate.db")
	_, stat := os.Stat(file)
	path := filepath.Join(dir, "key")
	k, err := os.ReadFile(path)
	if os.IsNotExist(err) && os.IsNotExist(stat) {
		k = random(32)
		err = os.WriteFile(path, k, 0600)
	}
	must(err)
	b, e := aes.NewCipher(k)
	must(e)
	box, e := cipher.NewGCMWithRandomNonce(b)
	must(e)
	db, e := gorm.Open(gormlite.Open(file), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	must(e)
	sql, e := db.DB()
	must(e)
	sql.SetMaxOpenConns(1)
	must(db.AutoMigrate(&Admin{}, &Account{}, &Subscription{}, &Daily{}, &Event{}))
	a := &App{db: db, dir: dir, host: host, demo: demo, box: box, engine: socketEngine{}, sessions: map[string]time.Time{}, attempts: map[string][]time.Time{}, jobs: map[string]string{}}
	if demo {
		a.engine = &simulator{states: map[string]string{}}
	}
	var admin Admin
	e = db.First(&admin, 1).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		a.reset()
	} else {
		must(e)
	}
	return a
}
func (a *App) reset() {
	s := token(18)
	h, e := bcrypt.GenerateFromPassword([]byte(s), 12)
	must(e)
	must(os.WriteFile(filepath.Join(a.dir, "initial-password"), []byte(s+"\n"), 0600))
	must(a.db.Save(&Admin{1, h}).Error)
	log.Print("admin password written to ", a.dir, "/initial-password")
}
func (a *App) audit(action, target, result string) {
	if e := a.db.Create(&Event{Action: action, Target: target, Result: result}).Error; e != nil {
		log.Print("audit write failed")
	}
}
func fail(c *gin.Context, n int, s string) { c.AbortWithStatusJSON(n, gin.H{"error": s}) }
func (a *App) authorized(c *gin.Context) bool {
	if a.demo {
		return true
	}
	s, _ := c.Cookie("__Host-vgate")
	a.auth.Lock()
	defer a.auth.Unlock()
	return time.Now().Before(a.sessions[digest(s)])
}
func (a *App) password(s string) bool {
	var adm Admin
	return a.db.First(&adm, 1).Error == nil && bcrypt.CompareHashAndPassword(adm.Hash, []byte(s)) == nil
}
func (a *App) login(c *gin.Context) {
	var v struct{ Password, Name string }
	if c.ShouldBindJSON(&v) != nil {
		fail(c, 400, "请输入登录信息")
		return
	}
	ip := c.GetHeader("X-Real-IP")
	now := time.Now()
	a.auth.Lock()
	for key, arr := range a.attempts {
		for len(arr) > 0 && now.Sub(arr[0]) > time.Minute {
			arr = arr[1:]
		}
		if len(arr) == 0 {
			delete(a.attempts, key)
		} else {
			a.attempts[key] = arr
		}
	}
	if len(a.attempts[ip]) >= 6 {
		a.auth.Unlock()
		fail(c, 429, "尝试次数过多，请一分钟后重试")
		return
	}
	a.attempts[ip] = append(a.attempts[ip], now)
	a.auth.Unlock()
	a.passwordMu.Lock()
	defer a.passwordMu.Unlock()
	if !a.password(v.Password) || v.Name != "admin" {
		a.audit("登录", ip, "失败")
		fail(c, 401, "用户名或密码不正确")
		return
	}
	s := token(32)
	a.auth.Lock()
	delete(a.attempts, ip)
	for id, exp := range a.sessions {
		if now.After(exp) {
			delete(a.sessions, id)
		}
	}
	a.sessions[digest(s)] = now.Add(8 * time.Hour)
	a.auth.Unlock()
	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie("__Host-vgate", s, 28800, "/", "", true, true)
	a.audit("登录", ip, "成功")
	c.JSON(200, true)
}
func (a *App) router() *gin.Engine {
	r := gin.New()
	r.Use(gin.CustomRecoveryWithWriter(nil, func(c *gin.Context, _ any) {
		log.Print("internal error: ", c.FullPath())
		fail(c, 500, "内部错误")
	}))
	_ = r.SetTrustedProxies(nil)
	r.Use(func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Cache-Control", "no-store")
		c.Header("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; object-src 'none'")
		c.Header("Referrer-Policy", "no-referrer")
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8192)
		if c.Request.Method != "GET" && (c.GetHeader("X-Vgate") != "1" || (!a.demo && c.GetHeader("Origin") != "https://"+a.host)) {
			fail(c, 403, "请求来源无效")
			return
		}
		c.Next()
	})
	root, _ := fs.Sub(web, "dist")
	assets, _ := fs.Sub(root, "assets")
	r.StaticFS("/assets", http.FS(assets))
	r.GET("/", func(c *gin.Context) { c.FileFromFS("/", http.FS(root)) })
	r.GET("/logo.svg", func(c *gin.Context) { c.FileFromFS("logo.svg", http.FS(root)) })
	r.GET("/sub/:token", a.subscribe)
	r.POST("/api/login", a.login)
	api := r.Group("/api")
	api.Use(func(c *gin.Context) {
		if !a.authorized(c) {
			fail(c, 401, "请重新登录")
			return
		}
		c.Next()
	})
	api.POST("/logout", func(c *gin.Context) {
		s, _ := c.Cookie("__Host-vgate")
		a.auth.Lock()
		delete(a.sessions, digest(s))
		a.auth.Unlock()
		c.SetCookie("__Host-vgate", "", -1, "/", "", true, true)
		c.JSON(200, true)
	})
	api.POST("/password", func(c *gin.Context) {
		a.passwordMu.Lock()
		defer a.passwordMu.Unlock()
		var v struct{ Old, New string }
		if a.demo || c.ShouldBindJSON(&v) != nil || len(v.New) < 12 || len(v.New) > 72 || !a.password(v.Old) {
			fail(c, 400, "原密码错误或新密码长度不符（12–72 字节）")
			return
		}
		h, e := bcrypt.GenerateFromPassword([]byte(v.New), 12)
		if e != nil || a.db.Save(&Admin{1, h}).Error != nil {
			fail(c, 500, "保存失败")
			return
		}
		a.auth.Lock()
		a.sessions = map[string]time.Time{}
		a.auth.Unlock()
		os.Remove(filepath.Join(a.dir, "initial-password"))
		a.audit("修改密码", "admin", "成功")
		c.JSON(200, true)
	})
	api.GET("/overview", a.overview)
	api.GET("/usage/:id", a.history)
	api.GET("/progress", a.progress)
	api.POST("/service/:id/:action", a.action)
	api.POST("/subscriptions/:action", a.subscription)
	api.POST("/accounts/:action", a.account)
	return r
}
func (a *App) secret(x Account) (string, error) {
	v, e := a.box.Open(nil, nil, x.Secret, []byte(fmt.Sprint(x.Protocol, ":", x.Name)))
	return string(v), e
}
