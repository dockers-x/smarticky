package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"smarticky/ent"
	"smarticky/ent/note"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	_ "github.com/lib-x/entsqlite"
)

func TestDailyNotesAreUniquePerAccountAndDate(t *testing.T) {
	ctx := t.Context()
	driver, err := entsql.Open(dialect.SQLite, "file:"+filepath.ToSlash(filepath.Join(t.TempDir(), "test.db"))+"?_pragma=busy_timeout(10000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_txlock=immediate")
	if err != nil {
		t.Fatal(err)
	}
	client := ent.NewClient(ent.Driver(driver))
	defer client.Close()
	if err := client.Schema.Create(ctx); err != nil {
		t.Fatal(err)
	}
	owner := client.User.Create().SetUsername("owner").SetPasswordHash("hash").SaveX(ctx)
	other := client.User.Create().SetUsername("other").SetPasswordHash("hash").SaveX(ctx)
	client.Note.Create().SetUserID(owner.ID).SetTitle("2026-12-01").SaveX(ctx)
	h := NewHandler(client, nil)
	open := func(userID int, date string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/notes/daily/"+date, nil)
		rec := httptest.NewRecorder()
		c := echo.New().NewContext(req, rec)
		c.Set("user_id", userID)
		c.SetParamNames("date")
		c.SetParamValues(date)
		if err := h.OpenDailyNote(c); err != nil {
			t.Error(err)
		}
		return rec
	}
	decode := func(rec *httptest.ResponseRecorder) NoteResponse {
		t.Helper()
		var response NoteResponse
		if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
			t.Fatal(err)
		}
		return response
	}
	if rec := open(owner.ID, "2026-02-29"); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid date status = %d", rec.Code)
	}

	var responses [6]*httptest.ResponseRecorder
	var callers sync.WaitGroup
	for i := range responses {
		callers.Go(func() { responses[i] = open(owner.ID, "2026-12-01") })
	}
	callers.Wait()
	var id uuid.UUID
	var created int
	for _, rec := range responses {
		if rec.Code == http.StatusCreated {
			created++
		} else if rec.Code != http.StatusOK {
			t.Fatalf("open status = %d, body = %s", rec.Code, rec.Body.String())
		}
		response := decode(rec)
		if id == uuid.Nil {
			id = response.ID
		}
		if response.ID != id || response.DailyDate == nil || *response.DailyDate != "2026-12-01" {
			t.Fatalf("unexpected daily note: %+v", response)
		}
	}
	if created != 1 {
		t.Fatalf("created %d daily notes, want 1", created)
	}
	if rec := open(other.ID, "2026-12-01"); rec.Code != http.StatusCreated || decode(rec).ID == id {
		t.Fatal("each account needs its own daily note")
	}
	client.Note.UpdateOneID(id).SetTitle("Renamed").SetContent("Journal").SaveX(ctx)
	if rec := open(owner.ID, "2026-12-01"); rec.Code != http.StatusOK || decode(rec).Title != "Renamed" {
		t.Fatal("opening the day should reuse the renamed note")
	}
	client.Note.UpdateOneID(id).SetIsDeleted(true).SaveX(ctx)
	if rec := open(owner.ID, "2026-12-01"); rec.Code != http.StatusConflict {
		t.Fatalf("trashed daily note status = %d", rec.Code)
	}
	client.Note.DeleteOneID(id).ExecX(ctx)
	if rec := open(owner.ID, "2026-12-01"); rec.Code != http.StatusCreated || decode(rec).ID == id {
		t.Fatal("permanent deletion should release the date")
	}
}

func TestQuickNoteLookupReturnsOwnedMetadataInRequestOrder(t *testing.T) {
	ctx := t.Context()
	client, err := ent.Open(dialect.SQLite, "file:quick_notes?mode=memory&cache=shared&_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if err := client.Schema.Create(ctx); err != nil {
		t.Fatal(err)
	}
	owner := client.User.Create().SetUsername("owner").SetPasswordHash("hash").SaveX(ctx)
	other := client.User.Create().SetUsername("other").SetPasswordHash("hash").SaveX(ctx)
	first := client.Note.Create().SetUserID(owner.ID).SetTitle("Alpha").SetContent("PRIVATE_BODY").SetProtectionMode(note.ProtectionModePassword).SaveX(ctx)
	second := client.Note.Create().SetUserID(owner.ID).SetTitle("Alpha two").SetDailyDate("2026-12-01").SaveX(ctx)
	trash := client.Note.Create().SetUserID(owner.ID).SetTitle("Alpha trash").SetIsDeleted(true).SaveX(ctx)
	foreign := client.Note.Create().SetUserID(other.ID).SetTitle("Alpha foreign").SaveX(ctx)
	h := NewHandler(client, nil)
	lookup := func(q url.Values) []NoteMetadataResponse {
		t.Helper()
		req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/notes/quick?"+q.Encode(), nil)
		rec := httptest.NewRecorder()
		c := echo.New().NewContext(req, rec)
		c.Set("user_id", owner.ID)
		if err := h.FindNotesQuickly(c); err != nil {
			t.Fatal(err)
		}
		if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "PRIVATE_BODY") {
			t.Fatalf("unexpected response %d: %s", rec.Code, rec.Body.String())
		}
		var rows []NoteMetadataResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil {
			t.Fatal(err)
		}
		return rows
	}
	ids := strings.Join([]string{first.ID.String(), foreign.ID.String(), first.ID.String(), trash.ID.String(), second.ID.String()}, ",")
	if rows := lookup(url.Values{"ids": {ids}}); len(rows) != 2 || rows[0].ID != first.ID || !rows[0].ContentRedacted || rows[1].ID != second.ID {
		t.Fatalf("unexpected recent notes: %+v", rows)
	}
	if rows := lookup(url.Values{"q": {"alpha"}}); len(rows) != 2 {
		t.Fatalf("title search returned %d notes, want 2", len(rows))
	}
	if rows := lookup(url.Values{"q": {"2026-12-01"}}); len(rows) != 1 || rows[0].ID != second.ID {
		t.Fatalf("daily date search returned %+v", rows)
	}
	if rows := lookup(url.Values{"q": {"PRIVATE_BODY"}}); len(rows) != 0 {
		t.Fatalf("title search matched a note body: %+v", rows)
	}
}
