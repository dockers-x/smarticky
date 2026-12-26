package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
)

func main() { nsgo.Run(Root, nsgo.WindowSize(1060, 740)) }

func Root(cx *core.Scope) core.Node {
	cx.SetTitle("Smarticky Notes")
	db, err := openLibrary(cx.ConfigDir())
	if err != nil {
		return core.Text{Content: "无法打开本地笔记库，请检查存储权限和磁盘空间。"}
	}
	return workspace(cx, db)
}

type app struct {
	cx                                               *core.Scope
	db                                               *library
	rows                                             *core.Signal[[]entry]
	selected, query, title, body, status, saveStatus *core.Signal[string]
	settings, editing, busy, online, held            *core.Signal[bool]
	server, user, pass                               *core.Signal[string]
	current                                          entry
	limit                                            int
	failed                                           *core.Signal[bool]
	session                                          remote
	cancel                                           context.CancelFunc
	stopRefresh                                      func() bool
}

func workspace(cx *core.Scope, db *library) core.Node {
	text := func() *core.Signal[string] { return core.NewSignal(cx, "") }
	flag := func() *core.Signal[bool] { return core.NewSignal(cx, false) }
	a := &app{cx: cx, db: db, rows: core.NewSignalFunc(cx, []entry{}, nil), selected: text(), query: text(), title: text(), body: text(), status: text(), saveStatus: text(), settings: flag(), editing: flag(), busy: flag(), online: flag(), held: flag(), failed: flag(), server: text(), user: text(), pass: text(), limit: 100}
	a.status.Set("仅保存在本机")
	a.refresh()
	cx.OnBackPress(func() bool {
		if a.settings.Get() {
			a.settings.Set(false)
			a.pass.Set("")
			return true
		}
		if a.editing.Get() {
			a.back()
			return true
		}
		return false
	})
	cx.Cleanup(func() {
		if a.cancel != nil {
			a.cancel()
		}
		db.Close()
	})
	// A keychain record alone must not opt a freshly installed library in.
	if db.resume() {
		secrets := cx.Secrets()
		a.busy.Set(true)
		go func() {
			data, ok, _ := secrets.Get("sync")
			var r remote
			valid := ok && json.Unmarshal([]byte(data), &r) == nil && r.Token != ""
			cx.Post(func() {
				a.busy.Set(false)
				if valid {
					a.server.Set(r.Server)
					a.session = r
					a.online.Set(true)
					a.sync(false)
				} else {
					a.status.Set("仅本机 · 请重新登录同步")
				}
			})
		}()
	}
	var poll func()
	poll = func() {
		if a.online.Get() {
			a.sync(false)
		}
		cx.AfterFunc(30*time.Second, poll)
	}
	cx.AfterFunc(30*time.Second, poll)
	return a.layout()
}
func (a *app) refresh() {
	rows, err := a.db.list(strings.TrimSpace(a.query.Get()), a.limit)
	if err != nil {
		a.status.Set("读取本地列表失败")
		return
	}
	a.rows.Set(rows)
}
func (a *app) later() {
	if a.stopRefresh != nil {
		a.stopRefresh()
	}
	a.stopRefresh = a.cx.AfterFunc(180*time.Millisecond, a.refresh)
}
func (a *app) open(id string) {
	if a.failed.Get() {
		return
	}
	var n entry
	var err error
	if id != "" {
		n, err = a.db.get(id)
		if err != nil {
			a.status.Set("无法打开笔记")
			return
		}
	}
	a.current = n
	a.title.Set(n.Title)
	a.body.Set(n.Content)
	a.held.Set(n.Held)
	a.selected.Set(id)
	a.editing.Set(true)
	a.saveStatus.Set("")
	if id != "" {
		a.saveStatus.Set("已存本机")
	}
}
func (a *app) back() {
	if a.failed.Get() {
		return
	}
	a.editing.Set(false)
	a.selected.Set("")
	a.refresh()
}
func (a *app) save() {
	a.current.Title = a.title.Get()
	a.current.Content = a.body.Get()
	if err := a.db.save(&a.current); err != nil {
		a.failed.Set(true)
		a.saveStatus.Set("保存失败，请检查磁盘并重试")
		return
	}
	a.failed.Set(false)
	a.selected.Set(a.current.ID)
	a.held.Set(a.current.Held)
	a.saveStatus.Set("已存本机")
	a.later()
}
func (a *app) disconnect() {
	if err := a.db.setResume(false); err != nil {
		a.status.Set("无法保存断开设置，请检查磁盘并重试")
		return
	}
	if a.cancel != nil {
		a.cancel()
	}
	a.online.Set(false)
	a.session = remote{}
	a.status.Set("仅保存在本机")
	if err := a.cx.Secrets().Delete("sync"); err != nil {
		a.status.Set("已暂停，请检查系统密钥库中的登录凭据")
	}
}
func (a *app) sync(connect bool) {
	if a.busy.Get() {
		return
	}
	a.busy.Set(true)
	a.status.Set("正在同步…")
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	r, server, name, pass := a.session, a.server.Get(), a.user.Get(), a.pass.Get()
	a.pass.Set("")
	secrets := a.cx.Secrets()
	go func() {
		defer cancel()
		var err error
		var ephemeral bool
		if connect {
			r, err = login(ctx, server, name, pass)
		}
		if err == nil {
			err = a.db.reconcile(ctx, r)
		}
		if connect && err == nil {
			data, _ := json.Marshal(r)
			ephemeral = secrets.Set("sync", string(data)) != nil || a.db.setResume(true) != nil
		}
		a.cx.Post(func() {
			a.busy.Set(false)
			a.refresh()
			if err != nil {
				a.status.Set(err.Error())
				if errors.Is(err, errLogin) || errors.Is(err, errAccount) {
					a.online.Set(false)
					a.session = remote{}
				}
				return
			}
			a.session = r
			a.online.Set(true)
			a.status.Set("上次同步 " + time.Now().Format("15:04"))
			if ephemeral {
				a.status.Set("已同步 · 退出后需重新登录")
			}
			if id := a.selected.Get(); id != "" && !a.failed.Get() {
				n, e := a.db.get(id)
				if e != nil || n.Rev != a.current.Rev {
					a.saveStatus.Set("远端有变化 · 返回列表查看")
				} else {
					a.held.Set(n.Held)
				}
			}
		})
	}()
}
