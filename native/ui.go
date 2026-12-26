package main

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	"strings"
	"time"
)

var fill = core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), MinHeight: core.Pt(0), MinWidth: core.Pt(0)}

func row(nodes ...core.Node) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, MinHeight: core.Pt(48)}, Children: nodes}
}
func action(id, text string, icon func() *core.SVG, press func()) ui.Button {
	return ui.Button{TestID: id, Text: text, Icon: icon, OnPress: press, Variant: ui.ButtonGhost, Style: core.Style{Height: core.Pt(44), MinWidth: core.Pt(44)}}
}
func heading(text string) core.Node {
	return core.Text{Content: text, Style: fill.Merge(core.Style{FontSize: 26, FontWeight: 700})}
}
func (a *app) caption(f func() string) core.Node {
	return core.Text{ContentFunc: f, StyleFunc: func() core.Style { return core.Style{Color: a.cx.Palette().TextMuted, FontSize: 14, LineHeight: 21} }}
}
func (a *app) layout() core.Node {
	cx := a.cx
	t := core.DefaultTheme().Clone()
	t.Light.Background = core.RGB(0xF6F3EC)
	t.Light.Surface = core.RGB(0xFFFCF7)
	t.Light.Text = core.RGB(0x29251F)
	t.Light.TextMuted = core.RGB(0x70675C)
	t.Light.Accent = core.RGB(0xB64011)
	t.Dark.Background = core.RGB(0x211F1D)
	t.Dark.Surface = core.RGB(0x2C2925)
	t.Dark.Accent = core.RGB(0xFFAD7D)
	t.Dark.AccentText = core.RGB(0x31190D)
	for _, p := range []*core.Palette{&t.Light, &t.Dark} {
		p.Focus = p.Accent
		p.AccentHover = p.Text.Faded(.08).Over(p.Accent)
		p.AccentPressed = p.Text.Faded(.15).Over(p.Accent)
	}
	cx.SetTheme(t)
	compact := core.NewMemo(cx, func() bool { return cx.Env().Window().Width < 700 })
	return core.View{StyleFunc: func() core.Style {
		pad := cx.Env().SafeArea()
		pad.Bottom = max(pad.Bottom, cx.Env().KeyboardHeight())
		return core.Style{Width: core.Pct(100), Height: core.Pct(100), Padding: pad, Background: cx.Palette().Background, Color: cx.Palette().Text}
	}, Children: []core.Node{
		core.Show{When: a.settings.Get, Then: a.connection, Else: func(*core.Scope) core.Node {
			return core.Show{When: compact.Get, Then: func(*core.Scope) core.Node {
				return core.Show{When: a.editing.Get, Then: func(*core.Scope) core.Node { return a.editor(true) }, Else: func(*core.Scope) core.Node { return a.sidebar(true) }}
			}, Else: func(*core.Scope) core.Node {
				return core.View{Style: fill.Merge(core.Style{Direction: core.Row}), Children: []core.Node{a.sidebar(false), core.Show{When: a.editing.Get, Then: func(*core.Scope) core.Node { return a.editor(false) }, Else: func(*core.Scope) core.Node {
					return core.View{Style: fill.Merge(core.Style{AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 16}), Children: []core.Node{core.Text{Content: "Smarticky Notes", Style: core.Style{FontSize: 28, FontWeight: 600}}, a.caption(func() string { return "选择一篇笔记，或开始记录。" })}}
				}}}}
			}}
		}},
	}}
}
func (a *app) newButton() core.Node {
	b := action("new", "新建笔记", lucide.SquarePen, func() { a.open("") })
	b.Variant = ui.ButtonPrimary
	return b
}
func (a *app) sidebar(phone bool) core.Node {
	s := fill
	if !phone {
		s = core.Style{Width: core.Pt(320)}
	}
	s.Padding = core.All(16)
	s.Gap = 10
	list := core.List{TestID: "list", Style: fill, EstimatedSize: 92, Count: func() int { return len(a.rows.Get()) }, Key: func(i int) any { return a.rows.Get()[i].ID }, OnLoadMore: func() {
		if len(a.rows.Get()) == a.limit {
			a.limit += 100
			a.refresh()
		}
	}, Row: func(cx *core.Scope, r core.ListRow) core.Node {
		return core.Dynamic(func(*core.Scope) core.Node {
			rows := a.rows.Get()
			if r.Index() < 0 || r.Index() >= len(rows) {
				return nil
			}
			n := rows[r.Index()]
			title := strings.TrimSpace(n.Title)
			if title == "" {
				title = "未命名笔记"
			}
			summary := strings.Join(strings.Fields(n.Content), " ")
			if summary == "" {
				summary = "暂无正文"
			}
			label := time.Unix(0, n.Changed).Format("01/02 15:04")
			if n.Held {
				label += " · 保留本地副本"
			} else if n.Dirty && a.online.Get() {
				label += " · 待同步"
			}
			return core.View{TestID: "note-" + n.ID, Role: core.RoleButton, Label: title, OnPress: func(core.PressEvent) { a.open(n.ID) }, StyleFunc: func() core.Style {
				p := cx.Palette()
				style := core.Style{Padding: core.All(12), Gap: 5, CornerRadius: 10}
				if a.selected.Get() == n.ID {
					style.Background = p.Accent.Faded(.11).Over(p.Background)
				}
				return style
			}, Children: []core.Node{
				core.Text{Content: title, Style: core.Style{FontSize: 17, FontWeight: 600}, MaxLines: 1}, core.Text{Content: summary, StyleFunc: func() core.Style { return core.Style{FontSize: 15, Color: cx.Palette().TextMuted} }, MaxLines: 1}, a.caption(func() string { return label }),
			}}
		})
	}}
	return core.View{Style: s, Children: []core.Node{
		row(heading("全部笔记"), action("settings", "同步", lucide.Cloud, func() { a.settings.Set(true) })),
		ui.Input{TestID: "search", Value: a.query.Get, Placeholder: "搜索标题或正文", OnChange: func(v string) { a.query.Set(v); a.limit = 100; a.later() }, Style: core.Style{Height: core.Pt(44)}},
		core.Show{When: func() bool { return len(a.rows.Get()) > 0 }, Then: func(*core.Scope) core.Node { return list }, Else: func(*core.Scope) core.Node {
			return core.View{Style: fill.Merge(core.Style{JustifyContent: core.JustifyCenter, AlignItems: core.AlignCenter}), Children: []core.Node{a.caption(func() string {
				if a.query.Get() != "" {
					return "没有匹配的笔记"
				}
				return "还没有笔记，离线也可以写。"
			})}}
		}},
		a.caption(a.status.Get), a.newButton(),
	}}
}
func (a *app) editor(phone bool) core.Node {
	px := core.Points(38)
	if phone {
		px = 18
	}
	return core.View{StyleFunc: func() core.Style {
		return fill.Merge(core.Style{Background: a.cx.Palette().Surface, Padding: core.Edges{Left: px, Right: px, Top: 12, Bottom: 16}, Gap: 12})
	}, Children: []core.Node{
		row(action("back", "笔记", lucide.ChevronLeft, a.back), core.View{Style: fill}, a.caption(a.saveStatus.Get)),
		core.Show{When: a.failed.Get, Then: func(*core.Scope) core.Node { return ui.Button{Text: "重新保存", OnPress: a.save} }},
		core.Show{When: a.held.Get, Then: func(*core.Scope) core.Node {
			return a.caption(func() string { return "此副本仅留在本机，不会覆盖服务端。" })
		}},
		core.Input{TestID: "title", Value: a.title.Get, Placeholder: "标题", OnChange: func(v string) { a.title.Set(v); a.save() }, Style: core.Style{Height: core.Pt(48), FontSize: 25, FontWeight: 700}},
		core.Input{TestID: "body", Value: a.body.Get, Multiline: true, Placeholder: "记下此刻的想法…", OnChange: func(v string) { a.body.Set(v); a.save() }, Style: fill.Merge(core.Style{FontSize: 18, LineHeight: 29})},
	}}
}
func (a *app) connection(*core.Scope) core.Node {
	close := func() { a.settings.Set(false); a.pass.Set("") }
	return core.Scroll{Style: fill, Children: []core.Node{core.View{Style: core.Style{Width: core.Pct(100), MaxWidth: core.Pt(580), AlignSelf: core.AlignCenter, Padding: core.All(20), Gap: 16}, Children: []core.Node{
		row(action("close", "返回", lucide.ChevronLeft, close), heading("双向同步")), a.caption(a.status.Get),
		core.Text{Content: "连接后会上传本机笔记，并下载此账号的普通笔记。仅同步标题和正文，不同步删除、附件和受保护的笔记。本机数据库未加密。", Style: core.Style{FontSize: 16, LineHeight: 25}},
		core.Show{When: a.online.Get, Then: func(*core.Scope) core.Node {
			return core.Group{core.Text{ContentFunc: a.server.Get}, ui.Button{Text: "立即同步", Icon: lucide.RefreshCw, Busy: a.busy.Get, OnPress: func() { a.sync(false) }}, ui.Button{Text: "停止同步，保留本地笔记", Disabled: a.busy.Get, Variant: ui.ButtonSecondary, OnPress: a.disconnect}}
		}, Else: func(*core.Scope) core.Node {
			return core.Group{
				ui.Input{TestID: "server", Placeholder: "https:// 服务器地址", Value: a.server.Get, OnChange: a.server.Set, NoAutoCorrect: true}, ui.Input{TestID: "user", Placeholder: "用户名", Value: a.user.Get, OnChange: a.user.Set, NoAutoCorrect: true}, ui.Input{TestID: "pass", Masked: true, Placeholder: "密码", Value: a.pass.Get, OnChange: a.pass.Set},
				a.caption(func() string { return "首次连接将本地笔记库绑定到该账号，不能直接切换账号。" }),
				ui.Button{TestID: "connect", Text: "连接并开启双向同步", Style: core.Style{Height: core.Pt(48)}, Busy: a.busy.Get, OnPress: func() { a.sync(true) }},
			}
		}},
	}}}}
}
