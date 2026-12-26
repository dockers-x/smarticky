package handler

import (
	"bytes"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"net/http/httptest"
	"smarticky/ent/enttest"
	"smarticky/ent/note"
	"testing"
)

func TestSyncRoundTrip(t *testing.T) {
	ctx := t.Context()
	db := enttest.Open(t, "sqlite3", "file:sync?mode=memory&cache=shared&_pragma=foreign_keys(1)")
	defer db.Close()
	u := db.User.Create().SetUsername("alice").SetPasswordHash("hash").SaveX(ctx)
	other := db.User.Create().SetUsername("bob").SetPasswordHash("hash").SaveX(ctx)
	h := &Handler{client: db}
	e := echo.New()
	call := func(id int, fn echo.HandlerFunc, body any, status int, out any) {
		t.Helper()
		data, _ := json.Marshal(body)
		r := httptest.NewRequest("PUT", "/", bytes.NewReader(data))
		r.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		c := e.NewContext(r, rec)
		c.Set("user_id", id)
		if err := fn(c); err != nil {
			e.HTTPErrorHandler(err, c)
		}
		if rec.Code != status {
			t.Fatalf("status %d %s", rec.Code, rec.Body.String())
		}
		if out != nil {
			if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
	}
	first := syncDocument{ID: uuid.New(), Title: "draft", Content: "local"}
	var ack, replay syncDocument
	call(u.ID, h.SyncWrite, first, 200, &ack)
	call(u.ID, h.SyncWrite, first, 200, &replay)
	if replay != ack || ack.Version == "" || db.Note.Query().CountX(ctx) != 1 {
		t.Fatal("duplicate upload")
	}
	call(other.ID, h.SyncWrite, first, 409, nil)
	webBase := bodyRevision(db.Note.GetX(ctx, first.ID))
	changed := ack
	changed.Content = "second"
	call(u.ID, h.SyncWrite, changed, 200, &replay)
	// A stale open browser must not roll back the other device's edit.
	req := httptest.NewRequest("PUT", "/", bytes.NewBufferString(`{"content":"stale web"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Note-Revision", webBase)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.Set("user_id", u.ID)
	c.SetParamNames("id")
	c.SetParamValues(first.ID.String())
	if err := h.UpdateNote(c); err != nil || rec.Code != 409 {
		t.Fatalf("stale web write: %d %v", rec.Code, err)
	}
	t.Logf("stale Web → HTTP %d; server content=%q", rec.Code, db.Note.GetX(ctx, first.ID).Content)
	ack.Title = "stale"
	call(u.ID, h.SyncWrite, ack, 409, nil)
	ids := map[string]any{"ids": []uuid.UUID{first.ID}}
	var rows []syncDocument
	call(u.ID, h.SyncRead, ids, 200, &rows)
	if len(rows) != 1 || rows[0] != replay {
		t.Fatal(rows)
	}
	call(other.ID, h.SyncRead, ids, 200, &rows)
	if len(rows) != 0 {
		t.Fatal(rows)
	}
	db.Note.UpdateOneID(first.ID).SetProtectionMode(note.ProtectionModePassword).ExecX(ctx)
	call(u.ID, h.SyncWrite, replay, 409, nil)
	call(u.ID, h.SyncRead, ids, 200, &rows)
	if len(rows) != 0 {
		t.Fatal(rows)
	}
	db.Note.DeleteOneID(first.ID).ExecX(ctx)
	call(u.ID, h.SyncWrite, replay, 409, nil)
}
