package main

import (
	"crypto/rand"
	"net"
	"os"
	"os/exec"
	"testing"
	"time"
)

// The test starts its own server and two fresh libraries. It cannot be pointed
// at an existing account or an external server.
func TestLiveSync(t *testing.T) {
	binary := os.Getenv("SMARTICKY_TEST_BINARY")
	if binary == "" {
		t.Skip("set SMARTICKY_TEST_BINARY to an absolute server binary path")
	}
	socket, e := net.Listen("tcp4", "127.0.0.1:0")
	must(t, e)
	addr := socket.Addr().String()
	_, port, e := net.SplitHostPort(addr)
	must(t, e)
	dir := t.TempDir()
	pass := rand.Text()
	ctx := t.Context()
	cmd := exec.CommandContext(ctx, binary)
	cmd.Dir = dir
	cmd.Env = []string{"PORT=" + port, "SMARTICKY_DATA_DIR=" + dir, "SMARTICKY_ADMIN_USERNAME=lab", "SMARTICKY_ADMIN_PASSWORD=" + pass}
	must(t, socket.Close())
	must(t, cmd.Start())
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	for deadline := time.Now().Add(30 * time.Second); ; {
		conn, err := net.DialTimeout("tcp", addr, time.Second)
		if err == nil {
			conn.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatal(err)
		}
		time.Sleep(100 * time.Millisecond)
	}
	r, e := login(ctx, "http://"+addr, "lab", pass)
	must(t, e)
	a, b := testLibrary(t, t.TempDir()), testLibrary(t, t.TempDir())
	n := entry{}
	n.Title = "双向同步实测"
	n.Content = "离线初稿"
	must(t, a.save(&n))
	run := func(db *library) { t.Helper(); must(t, db.reconcile(ctx, r)) }
	run(a)
	run(b)
	local, e := b.get(n.ID)
	must(t, e)
	if local.Content != n.Content {
		t.Fatal(local)
	}
	t.Log("A → server → B:", local.Content)
	local.Content = "手机二稿"
	must(t, b.save(&local))
	run(b)
	run(a)
	n, e = a.get(n.ID)
	must(t, e)
	if n.Content != local.Content {
		t.Fatal(n)
	}
	t.Log("B → server → A:", n.Content)
	n.Content = "A 冲突"
	local.Content = "B 冲突"
	must(t, a.save(&n))
	must(t, b.save(&local))
	run(a)
	run(b)
	entries, e := b.list("冲突", 99)
	must(t, e)
	hasA, hasB := false, false
	for _, x := range entries {
		if x.Content == n.Content && x.ID == n.ID {
			hasA = true
		}
		if x.Content == local.Content && x.Held {
			hasB = true
		}
		t.Logf("%s 仅本地=%t", x.Content, x.Held)
	}
	if !hasA || !hasB {
		t.Fatal(entries)
	}
}
