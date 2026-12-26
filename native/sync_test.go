package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func testLibrary(t *testing.T, dir string) *library {
	t.Helper()
	l, err := openLibrary(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return l
}
func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func TestOfflineReplay(t *testing.T) {
	dir := t.TempDir()
	l := testLibrary(t, dir)
	ctx := t.Context()
	n := entry{}
	n.Title = "离线"
	n.Content = "一"
	must(t, l.save(&n))
	must(t, l.Close())
	l = testLibrary(t, dir)
	var sent []document
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var d document
		if err := json.NewDecoder(r.Body).Decode(&d); err != nil {
			t.Error(err)
			return
		}
		sent = append(sent, d)
		if len(sent) == 1 {
			w.WriteHeader(503)
			return
		}
		if len(sent) == 2 {
			current, err := l.get(d.ID)
			if err != nil {
				t.Error(err)
				return
			}
			current.Content = "三"
			if err = l.save(&current); err != nil {
				t.Error(err)
			}
		}
		d.Version = fmt.Sprintf("v%d", len(sent))
		json.NewEncoder(w).Encode(d)
	}))
	defer s.Close()
	r := remote{Server: s.URL}
	if l.push(ctx, r, n.ID) == nil {
		t.Fatal("lost ACK should not be confirmed")
	}
	n.Content = "二"
	must(t, l.save(&n))
	must(t, l.Close())
	l = testLibrary(t, dir)
	must(t, l.push(ctx, r, n.ID))
	cur, err := l.get(n.ID)
	must(t, err)
	if cur.Content != "三" || !cur.Dirty || cur.Version != "v2" {
		t.Fatal(cur)
	}
	must(t, l.push(ctx, r, n.ID))
	cur, err = l.get(n.ID)
	must(t, err)
	if cur.Dirty || sent[0] != sent[1] || sent[2].Content != "三" || sent[2].Version != "v2" {
		t.Fatal(sent)
	}
	t.Logf("lost ACK: replay=%t; saved during request: %s; dirty=%t", sent[0] == sent[1], cur.Content, cur.Dirty)
}
func TestAccountIsolation(t *testing.T) {
	l := testLibrary(t, t.TempDir())
	m := manifest{User: 1, Created: "a", Versions: map[string]string{}}
	must(t, l.bind("https://one", m))
	if !errors.Is(l.bind("https://two", m), errAccount) {
		t.Fatal("server changed")
	}
	m.User++
	if !errors.Is(l.bind("https://one", m), errAccount) {
		t.Fatal("user changed")
	}
	for _, u := range []string{"http://example.org", "https://u:p@example.org", "file:///etc", "http://127.0.0.1.example.com"} {
		if _, err := endpoint(u); err == nil {
			t.Fatal(u)
		}
	}
}
func TestStaleEditor(t *testing.T) {
	l := testLibrary(t, t.TempDir())
	n := entry{}
	n.Title = "before"
	must(t, l.save(&n))
	draft := n
	n.Content = "server"
	must(t, l.save(&n))
	draft.Content = "local"
	must(t, l.save(&draft))
	if !draft.Held || draft.ID == n.ID {
		t.Fatal(draft)
	}
}
func TestResumeNeedsConsent(t *testing.T) {
	dir := t.TempDir()
	l := testLibrary(t, dir)
	m := manifest{User: 1, Created: "first", Versions: map[string]string{}}
	must(t, l.bind("https://example.org", m))
	if l.resume() {
		t.Fatal("binding alone enabled uploads")
	}
	must(t, l.setResume(true))
	if !l.resume() {
		t.Fatal("could not enable")
	}
	must(t, l.setResume(false))
	must(t, l.Close())
	l = testLibrary(t, dir)
	if l.resume() || !errors.Is(l.bind("https://other.org", m), errAccount) {
		t.Fatal("pause lost or account unbound")
	}
}
