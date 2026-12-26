package main

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"testing"
)

func TestNativeEditing(t *testing.T) {
	for _, phone := range []bool{false, true} {
		t.Run(map[bool]string{true: "phone", false: "desktop"}[phone], func(t *testing.T) {
			dir := t.TempDir()
			l := testLibrary(t, dir)
			size := nsgotest.Size(1060, 740)
			if phone {
				size = nsgotest.Size(390, 844)
			}
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node { return workspace(cx, l) }, size)
			app.Press("id:new")
			app.Type("id:title", "随手记")
			app.Type("id:body", "不需要网络\n第二行")
			app.Press("id:back")
			rows, err := l.list("第二行", 10)
			must(t, err)
			if len(rows) != 1 {
				t.Fatal(rows)
			}
			app.Press("id:note-" + rows[0].ID)
			app.Find("id:body")
			app.Press("id:back")
			app.Press("id:settings")
			app.Find("id:connect")
			app.Press("id:close")
			t.Logf("offline SQLite: %s | %q", rows[0].Title, rows[0].Content)
		})
	}
}
