package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"smarticky/ent"
	"smarticky/ent/enttest"
	"smarticky/ent/note"
	searchsvc "smarticky/internal/search"

	"github.com/labstack/echo/v4"
	_ "github.com/lib-x/entsqlite"
)

func listNoteTitlesForTest(t *testing.T, h *Handler, userID int, target string) []string {
	t.Helper()

	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.Set("user_id", userID)

	if err := h.ListNotes(c); err != nil {
		t.Fatalf("ListNotes returned error: %v", err)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, rec.Code, rec.Body.String())
	}

	var got []struct {
		Title string `json:"title"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	titles := make([]string, 0, len(got))
	for _, item := range got {
		titles = append(titles, item.Title)
	}
	return titles
}

func TestNoteProtectionModeDefaultsToNone(t *testing.T) {
	ctx := context.Background()
	client := enttest.Open(t, "sqlite3", "file:TestNoteProtectionModeDefaultsToNone?mode=memory&cache=shared&_pragma=foreign_keys(1)")
	defer client.Close()

	u := client.User.Create().
		SetUsername("owner").
		SetPasswordHash("hash").
		SaveX(ctx)
	n := client.Note.Create().
		SetTitle("Plain note").
		SetContent("plain").
		SetUserID(u.ID).
		SaveX(ctx)

	if string(n.ProtectionMode) != "none" {
		t.Fatalf("expected protection_mode none, got %q", n.ProtectionMode)
	}
}

func TestUpdateNoteRejectsLegacyIsLockedField(t *testing.T) {
	ctx := context.Background()
	client := enttest.Open(t, "sqlite3", "file:TestUpdateNoteRejectsLegacyIsLockedField?mode=memory&cache=shared&_pragma=foreign_keys(1)")
	defer client.Close()
	u := client.User.Create().SetUsername("owner").SetPasswordHash("hash").SaveX(ctx)
	n := client.Note.Create().SetTitle("Note").SetUserID(u.ID).SaveX(ctx)

	req := httptest.NewRequest(http.MethodPut, "/api/notes/"+n.ID.String(), strings.NewReader(`{"is_locked":true}`))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.Set("user_id", u.ID)
	c.SetParamNames("id")
	c.SetParamValues(n.ID.String())

	if err := NewHandler(client, nil).UpdateNote(c); err != nil {
		t.Fatalf("UpdateNote returned error: %v", err)
	}
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestPasswordProtectedNoteRedactsUntilVerified(t *testing.T) {
	ctx := context.Background()
	client := enttest.Open(t, "sqlite3", "file:TestPasswordProtectedNoteRedactsUntilVerified?mode=memory&cache=shared&_pragma=foreign_keys(1)")
	defer client.Close()
	u := client.User.Create().SetUsername("owner").SetPasswordHash("hash").SaveX(ctx)
	hash, err := hashPassword("secret")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	n := client.Note.Create().
		SetTitle("Protected").
		SetContent("private body").
		SetProtectionMode(note.ProtectionModePassword).
		SetProtectionPasswordHash(hash).
		SetUserID(u.ID).
		SaveX(ctx)

	h := NewHandler(client, nil)
	e := echo.New()
	getReq := httptest.NewRequest(http.MethodGet, "/api/notes/"+n.ID.String(), nil)
	getRec := httptest.NewRecorder()
	getCtx := e.NewContext(getReq, getRec)
	getCtx.Set("user_id", u.ID)
	getCtx.SetParamNames("id")
	getCtx.SetParamValues(n.ID.String())
	if err := h.GetNote(getCtx); err != nil {
		t.Fatalf("GetNote returned error: %v", err)
	}
	var redacted NoteResponse
	if err := json.NewDecoder(getRec.Body).Decode(&redacted); err != nil {
		t.Fatalf("decode redacted response: %v", err)
	}
	if redacted.Content != "" || !redacted.ContentRedacted || redacted.ProtectionMode != "password" {
		t.Fatalf("expected redacted password note, got %+v", redacted)
	}

	verifyReq := httptest.NewRequest(http.MethodPost, "/api/notes/"+n.ID.String()+"/verify-password", strings.NewReader(`{"password":"secret"}`))
	verifyReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	verifyRec := httptest.NewRecorder()
	verifyCtx := e.NewContext(verifyReq, verifyRec)
	verifyCtx.Set("user_id", u.ID)
	verifyCtx.SetParamNames("id")
	verifyCtx.SetParamValues(n.ID.String())
	if err := h.VerifyNotePassword(verifyCtx); err != nil {
		t.Fatalf("VerifyNotePassword returned error: %v", err)
	}
	if verifyRec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", verifyRec.Code, verifyRec.Body.String())
	}
	if !strings.Contains(verifyRec.Body.String(), "private body") {
		t.Fatalf("expected verified response to include content, got %s", verifyRec.Body.String())
	}
}

func TestUpdateNoteStoresEncryptedPayloadAndRedactsContent(t *testing.T) {
	ctx := context.Background()
	client := enttest.Open(t, "sqlite3", "file:TestUpdateNoteStoresEncryptedPayloadAndRedactsContent?mode=memory&cache=shared&_pragma=foreign_keys(1)")
	defer client.Close()
	u := client.User.Create().SetUsername("owner").SetPasswordHash("hash").SaveX(ctx)
	n := client.Note.Create().
		SetTitle("Note").
		SetContent("plaintext").
		SetUserID(u.ID).
		SaveX(ctx)

	body := `{"protection_mode":"encrypted","encrypted_content":"ciphertext","encryption_alg":"aes-gcm","encryption_kdf":"argon2id","encryption_salt":"salt","encryption_nonce":"nonce"}`
	req := httptest.NewRequest(http.MethodPut, "/api/notes/"+n.ID.String(), strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.Set("user_id", u.ID)
	c.SetParamNames("id")
	c.SetParamValues(n.ID.String())

	if err := NewHandler(client, nil).UpdateNote(c); err != nil {
		t.Fatalf("UpdateNote returned error: %v", err)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var got NoteResponse
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got.ProtectionMode != "encrypted" || got.Content != "" || !got.ContentRedacted {
		t.Fatalf("expected encrypted redacted response, got %+v", got)
	}
	if got.EncryptedContent != "ciphertext" || got.EncryptionAlg != "aes-gcm" || got.EncryptionKDF != "argon2id" || got.EncryptionSalt != "salt" || got.EncryptionNonce != "nonce" {
		t.Fatalf("expected encrypted payload metadata in response, got %+v", got)
	}

	stored := client.Note.GetX(ctx, n.ID)
	if stored.Content != "" || stored.ProtectionMode != note.ProtectionModeEncrypted || stored.ProtectionPasswordHash != "" {
		t.Fatalf("expected encrypted note to store ciphertext only, got content=%q mode=%q password_hash=%q", stored.Content, stored.ProtectionMode, stored.ProtectionPasswordHash)
	}
}

func TestListNotesSearchesFullTextButTitleFilterOnlyMatchesTitle(t *testing.T) {
	ctx := context.Background()
	client := enttest.Open(t, "sqlite3", "file:TestListNotesSearchesFullTextButTitleFilterOnlyMatchesTitle?mode=memory&cache=shared&_pragma=foreign_keys(1)")
	defer client.Close()

	u := client.User.Create().
		SetUsername("owner").
		SetPasswordHash("hash").
		SaveX(ctx)
	client.Note.Create().
		SetTitle("Alpha title").
		SetContent("plain body").
		SetUserID(u.ID).
		SaveX(ctx)
	client.Note.Create().
		SetTitle("Body only").
		SetContent("alpha appears here").
		SetUserID(u.ID).
		SaveX(ctx)
	client.Note.Create().
		SetTitle("Unrelated").
		SetContent("plain body").
		SetUserID(u.ID).
		SaveX(ctx)

	h := NewHandler(client, nil)
	fullTextTitles := listNoteTitlesForTest(t, h, u.ID, "/api/notes?q=alpha")
	if len(fullTextTitles) != 2 {
		t.Fatalf("expected full-text search to match title and content, got %v", fullTextTitles)
	}

	titleTitles := listNoteTitlesForTest(t, h, u.ID, "/api/notes?title=alpha")
	if len(titleTitles) != 1 || titleTitles[0] != "Alpha title" {
		t.Fatalf("expected title filter to match only the title note, got %v", titleTitles)
	}
}

func TestListNotesWithSearchIndexFindsCreatedAndUpdatedBody(t *testing.T) {
	ctx := context.Background()
	client := enttest.Open(t, "sqlite3", "file:TestListNotesWithSearchIndexFindsCreatedAndUpdatedBody?mode=memory&cache=shared&_pragma=foreign_keys(1)")
	defer client.Close()

	u := client.User.Create().
		SetUsername("owner").
		SetPasswordHash("hash").
		SaveX(ctx)
	index, err := searchsvc.NewMemory()
	if err != nil {
		t.Fatalf("NewMemory: %v", err)
	}
	h := NewHandlerWithSearch(client, nil, index)
	e := echo.New()

	createReq := httptest.NewRequest(http.MethodPost, "/api/notes", strings.NewReader(`{"title":"Indexed note","content":"alphaunique body"}`))
	createReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	createRec := httptest.NewRecorder()
	createCtx := e.NewContext(createReq, createRec)
	createCtx.Set("user_id", u.ID)
	if err := h.CreateNote(createCtx); err != nil {
		t.Fatalf("CreateNote returned error: %v", err)
	}
	if createRec.Code != http.StatusCreated {
		t.Fatalf("expected status 201, got %d: %s", createRec.Code, createRec.Body.String())
	}
	var created NoteResponse
	if err := json.NewDecoder(createRec.Body).Decode(&created); err != nil {
		t.Fatalf("decode created response: %v", err)
	}

	titles := listNoteTitlesForTest(t, h, u.ID, "/api/notes?q=alphaunique")
	if len(titles) != 1 || titles[0] != "Indexed note" {
		t.Fatalf("expected created note to match indexed body, got %v", titles)
	}

	updateReq := httptest.NewRequest(http.MethodPut, "/api/notes/"+created.ID.String(), strings.NewReader(`{"content":"betaupdated body"}`))
	updateReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	updateRec := httptest.NewRecorder()
	updateCtx := e.NewContext(updateReq, updateRec)
	updateCtx.Set("user_id", u.ID)
	updateCtx.SetParamNames("id")
	updateCtx.SetParamValues(created.ID.String())
	if err := h.UpdateNote(updateCtx); err != nil {
		t.Fatalf("UpdateNote returned error: %v", err)
	}
	if updateRec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", updateRec.Code, updateRec.Body.String())
	}

	titles = listNoteTitlesForTest(t, h, u.ID, "/api/notes?q=betaupdated")
	if len(titles) != 1 || titles[0] != "Indexed note" {
		t.Fatalf("expected updated note to match indexed body, got %v", titles)
	}
	titles = listNoteTitlesForTest(t, h, u.ID, "/api/notes?q=alphaunique")
	if len(titles) != 0 {
		t.Fatalf("expected old indexed body to be replaced, got %v", titles)
	}
}

func TestListNotesIndexedSearchValidatesDatesWhenFullTextHasNoHits(t *testing.T) {
	ctx := context.Background()
	client := enttest.Open(t, "sqlite3", "file:TestListNotesIndexedSearchValidatesDatesWhenFullTextHasNoHits?mode=memory&cache=shared&_pragma=foreign_keys(1)")
	defer client.Close()

	u := client.User.Create().
		SetUsername("owner").
		SetPasswordHash("hash").
		SaveX(ctx)
	index, err := searchsvc.NewMemory()
	if err != nil {
		t.Fatalf("NewMemory: %v", err)
	}
	h := NewHandlerWithSearch(client, nil, index)

	for _, target := range []string{
		"/api/notes?q=does-not-match&created_from=not-a-date",
		"/api/notes?q=does-not-match&updated_from=not-a-date",
	} {
		e := echo.New()
		req := httptest.NewRequest(http.MethodGet, target, nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("user_id", u.ID)

		if err := h.ListNotes(c); err != nil {
			t.Fatalf("ListNotes returned error: %v", err)
		}
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected status %d for %s, got %d: %s", http.StatusBadRequest, target, rec.Code, rec.Body.String())
		}
	}
}

func TestListNotesIndexedSearchCombinesStructuredFiltersWithoutCandidateCutoff(t *testing.T) {
	ctx := context.Background()
	client := enttest.Open(t, "sqlite3", "file:TestListNotesIndexedSearchCombinesStructuredFiltersWithoutCandidateCutoff?mode=memory&cache=shared&_pragma=foreign_keys(1)")
	defer client.Close()

	u := client.User.Create().
		SetUsername("owner").
		SetPasswordHash("hash").
		SaveX(ctx)
	targetFolder := client.Folder.Create().
		SetName("Archive").
		SetUserID(u.ID).
		SaveX(ctx)
	workTag := client.Tag.Create().
		SetName("work").
		SetUserID(u.ID).
		SaveX(ctx)
	urgentTag := client.Tag.Create().
		SetName("urgent").
		SetUserID(u.ID).
		SaveX(ctx)

	index, err := searchsvc.NewMemory()
	if err != nil {
		t.Fatalf("NewMemory: %v", err)
	}

	const distractorCount = 10001
	distractorTime := time.Date(2026, 6, 20, 12, 0, 0, 0, time.UTC)
	for start := 0; start < distractorCount; start += 250 {
		end := start + 250
		if end > distractorCount {
			end = distractorCount
		}
		builders := make([]*ent.NoteCreate, 0, end-start)
		for i := start; i < end; i++ {
			builders = append(builders, client.Note.Create().
				SetTitle(fmt.Sprintf("broadneedle distractor %05d", i)).
				SetContent("broadneedle broadneedle broadneedle broadneedle broadneedle").
				SetCreatedAt(distractorTime).
				SetUpdatedAt(distractorTime).
				SetUserID(u.ID))
		}
		rows := client.Note.CreateBulk(builders...).SaveX(ctx)
		for _, row := range rows {
			if err := index.IndexDocument(searchsvc.Document{
				ID:             row.ID.String(),
				UserID:         u.ID,
				Title:          row.Title,
				Content:        row.Content,
				ProtectionMode: string(row.ProtectionMode),
				IsDeleted:      row.IsDeleted,
				CreatedAt:      row.CreatedAt,
				UpdatedAt:      row.UpdatedAt,
			}); err != nil {
				t.Fatalf("IndexDocument distractor: %v", err)
			}
		}
	}

	targetTime := time.Date(2026, 6, 22, 9, 30, 0, 0, time.UTC)
	target := client.Note.Create().
		SetTitle("specialtitle target").
		SetContent("broadneedle").
		SetIsStarred(true).
		SetIsDeleted(true).
		SetCreatedAt(targetTime).
		SetUpdatedAt(targetTime).
		SetUserID(u.ID).
		SetFolderID(targetFolder.ID).
		SaveX(ctx)
	target = target.Update().AddTags(workTag, urgentTag).SetUpdatedAt(targetTime).SaveX(ctx)
	if err := index.IndexNote(ctx, target); err != nil {
		t.Fatalf("IndexNote target: %v", err)
	}

	h := NewHandlerWithSearch(client, nil, index)
	titles := listNoteTitlesForTest(t, h, u.ID,
		"/api/notes?q=broadneedle&trash=true&starred=true&folder_id="+targetFolder.ID.String()+
			"&tags=work,urgent&title=specialtitle"+
			"&created_from=2026-06-22&created_to=2026-06-22"+
			"&updated_from=2026-06-22&updated_to=2026-06-22&timezone=UTC")
	if len(titles) != 1 || titles[0] != "specialtitle target" {
		t.Fatalf("expected target note after full-text and structured filters, got %v", titles)
	}
}

func TestListNotesFiltersByTag(t *testing.T) {
	ctx := context.Background()
	client := enttest.Open(t, "sqlite3", "file:TestListNotesFiltersByTag?mode=memory&cache=shared&_pragma=foreign_keys(1)")
	defer client.Close()

	u := client.User.Create().
		SetUsername("owner").
		SetPasswordHash("hash").
		SaveX(ctx)

	taggedNote := client.Note.Create().
		SetTitle("Tagged note").
		SetContent("tagged").
		SetUserID(u.ID).
		SaveX(ctx)
	client.Note.Create().
		SetTitle("Plain note").
		SetContent("plain").
		SetUserID(u.ID).
		SaveX(ctx)

	workTag := client.Tag.Create().
		SetName("work").
		SetUserID(u.ID).
		SaveX(ctx)
	client.Tag.Create().
		SetName("personal").
		SetUserID(u.ID).
		SaveX(ctx)

	taggedNote.Update().AddTags(workTag).SaveX(ctx)

	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/api/notes?tags=work", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.Set("user_id", u.ID)

	h := NewHandler(client, nil)
	if err := h.ListNotes(c); err != nil {
		t.Fatalf("ListNotes returned error: %v", err)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, rec.Code, rec.Body.String())
	}

	var got []struct {
		Title string `json:"title"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if len(got) != 1 {
		t.Fatalf("expected 1 note, got %d", len(got))
	}
	if got[0].Title != "Tagged note" {
		t.Fatalf("expected Tagged note, got %q", got[0].Title)
	}
}

func TestListNotesFiltersByMultipleTagsWithAndSemantics(t *testing.T) {
	ctx := context.Background()
	client := enttest.Open(t, "sqlite3", "file:TestListNotesFiltersByMultipleTagsWithAndSemantics?mode=memory&cache=shared&_pragma=foreign_keys(1)")
	defer client.Close()

	u := client.User.Create().
		SetUsername("owner").
		SetPasswordHash("hash").
		SaveX(ctx)
	both := client.Note.Create().
		SetTitle("both tags").
		SetUserID(u.ID).
		SaveX(ctx)
	workOnly := client.Note.Create().
		SetTitle("work only").
		SetUserID(u.ID).
		SaveX(ctx)

	workTag := client.Tag.Create().
		SetName("work").
		SetUserID(u.ID).
		SaveX(ctx)
	urgentTag := client.Tag.Create().
		SetName("urgent").
		SetUserID(u.ID).
		SaveX(ctx)

	both.Update().AddTags(workTag, urgentTag).SaveX(ctx)
	workOnly.Update().AddTags(workTag).SaveX(ctx)

	h := NewHandler(client, nil)
	titles := listNoteTitlesForTest(t, h, u.ID, "/api/notes?tags=work,urgent")
	if len(titles) != 1 || titles[0] != "both tags" {
		t.Fatalf("expected only note with both tags, got %v", titles)
	}
}

func TestListNotesDateFiltersUseRequestedTimeZone(t *testing.T) {
	ctx := context.Background()
	client := enttest.Open(t, "sqlite3", "file:TestListNotesDateFiltersUseRequestedTimeZone?mode=memory&cache=shared&_pragma=foreign_keys(1)")
	defer client.Close()

	u := client.User.Create().
		SetUsername("owner").
		SetPasswordHash("hash").
		SaveX(ctx)

	matchesShanghaiDay := time.Date(2026, 6, 21, 16, 30, 0, 0, time.UTC)
	outsideShanghaiDay := time.Date(2026, 6, 22, 16, 30, 0, 0, time.UTC)
	client.Note.Create().
		SetTitle("local june 22").
		SetCreatedAt(matchesShanghaiDay).
		SetUpdatedAt(matchesShanghaiDay).
		SetUserID(u.ID).
		SaveX(ctx)
	client.Note.Create().
		SetTitle("local june 23").
		SetCreatedAt(outsideShanghaiDay).
		SetUpdatedAt(outsideShanghaiDay).
		SetUserID(u.ID).
		SaveX(ctx)

	h := NewHandler(client, nil)
	titles := listNoteTitlesForTest(t, h, u.ID, "/api/notes?created_from=2026-06-22&created_to=2026-06-22&timezone=Asia/Shanghai")
	if len(titles) != 1 || titles[0] != "local june 22" {
		t.Fatalf("expected only note inside Asia/Shanghai June 22, got %v", titles)
	}
}

func TestAddTagToNoteRejectsTagOwnedByAnotherUser(t *testing.T) {
	ctx := context.Background()
	client := enttest.Open(t, "sqlite3", "file:TestAddTagToNoteRejectsTagOwnedByAnotherUser?mode=memory&cache=shared&_pragma=foreign_keys(1)")
	defer client.Close()

	owner := client.User.Create().
		SetUsername("owner").
		SetPasswordHash("hash").
		SaveX(ctx)
	other := client.User.Create().
		SetUsername("other").
		SetPasswordHash("hash").
		SaveX(ctx)

	n := client.Note.Create().
		SetTitle("Owner note").
		SetUserID(owner.ID).
		SaveX(ctx)
	otherTag := client.Tag.Create().
		SetName("other-tag").
		SetUserID(other.ID).
		SaveX(ctx)

	e := echo.New()
	req := httptest.NewRequest(http.MethodPost, "/api/notes/"+n.ID.String()+"/tags/"+otherTag.ID.String(), nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.Set("user_id", owner.ID)
	c.SetParamNames("noteId", "tagId")
	c.SetParamValues(n.ID.String(), otherTag.ID.String())

	h := NewHandler(client, nil)
	if err := h.AddTagToNote(c); err != nil {
		t.Fatalf("AddTagToNote returned error: %v", err)
	}
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected status %d, got %d: %s", http.StatusNotFound, rec.Code, rec.Body.String())
	}

	tags := n.QueryTags().AllX(ctx)
	if len(tags) != 0 {
		t.Fatalf("expected no tags attached, got %d", len(tags))
	}
}

func TestVerifyNotePasswordRejectsOtherUsersNote(t *testing.T) {
	ctx := context.Background()
	client := enttest.Open(t, "sqlite3", "file:TestVerifyNotePasswordRejectsOtherUsersNote?mode=memory&cache=shared&_pragma=foreign_keys(1)")
	defer client.Close()

	owner := client.User.Create().
		SetUsername("owner").
		SetPasswordHash("hash").
		SaveX(ctx)
	other := client.User.Create().
		SetUsername("other").
		SetPasswordHash("hash").
		SaveX(ctx)

	passwordHash, err := hashPassword("secret")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	n := client.Note.Create().
		SetTitle("Owner note").
		SetContent("private").
		SetProtectionMode(note.ProtectionModePassword).
		SetProtectionPasswordHash(passwordHash).
		SetUserID(owner.ID).
		SaveX(ctx)

	h := NewHandler(client, nil)

	e := echo.New()
	ownerReq := httptest.NewRequest(http.MethodPost, "/api/notes/"+n.ID.String()+"/verify-password", strings.NewReader(`{"password":"secret"}`))
	ownerReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	ownerRec := httptest.NewRecorder()
	ownerCtx := e.NewContext(ownerReq, ownerRec)
	ownerCtx.Set("user_id", owner.ID)
	ownerCtx.SetParamNames("id")
	ownerCtx.SetParamValues(n.ID.String())

	if err := h.VerifyNotePassword(ownerCtx); err != nil {
		t.Fatalf("VerifyNotePassword returned error for owner: %v", err)
	}
	if ownerRec.Code != http.StatusOK {
		t.Fatalf("expected owner status %d, got %d: %s", http.StatusOK, ownerRec.Code, ownerRec.Body.String())
	}

	otherReq := httptest.NewRequest(http.MethodPost, "/api/notes/"+n.ID.String()+"/verify-password", strings.NewReader(`{"password":"secret"}`))
	otherReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	otherRec := httptest.NewRecorder()
	otherCtx := e.NewContext(otherReq, otherRec)
	otherCtx.Set("user_id", other.ID)
	otherCtx.SetParamNames("id")
	otherCtx.SetParamValues(n.ID.String())

	if err := h.VerifyNotePassword(otherCtx); err != nil {
		t.Fatalf("VerifyNotePassword returned error for other user: %v", err)
	}
	if otherRec.Code != http.StatusNotFound {
		t.Fatalf("expected other user status %d, got %d: %s", http.StatusNotFound, otherRec.Code, otherRec.Body.String())
	}
}

func TestEmptyTrashDeletesOnlyCurrentUsersDeletedNotes(t *testing.T) {
	ctx := context.Background()
	client := enttest.Open(t, "sqlite3", "file:TestEmptyTrashDeletesOnlyCurrentUsersDeletedNotes?mode=memory&cache=shared&_pragma=foreign_keys(1)")
	defer client.Close()

	owner := client.User.Create().
		SetUsername("owner").
		SetPasswordHash("hash").
		SaveX(ctx)
	other := client.User.Create().
		SetUsername("other").
		SetPasswordHash("hash").
		SaveX(ctx)

	client.Note.Create().
		SetTitle("owner active").
		SetUserID(owner.ID).
		SaveX(ctx)
	client.Note.Create().
		SetTitle("owner trash").
		SetIsDeleted(true).
		SetUserID(owner.ID).
		SaveX(ctx)
	client.Note.Create().
		SetTitle("other trash").
		SetIsDeleted(true).
		SetUserID(other.ID).
		SaveX(ctx)

	e := echo.New()
	req := httptest.NewRequest(http.MethodDelete, "/api/notes/trash", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.Set("user_id", owner.ID)

	h := NewHandler(client, nil)
	if err := h.EmptyTrash(c); err != nil {
		t.Fatalf("EmptyTrash returned error: %v", err)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, rec.Code, rec.Body.String())
	}

	var got struct {
		DeletedCount int `json:"deleted_count"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got.DeletedCount != 1 {
		t.Fatalf("expected one deleted note, got %d", got.DeletedCount)
	}

	remaining := client.Note.Query().CountX(ctx)
	if remaining != 2 {
		t.Fatalf("expected two remaining notes, got %d", remaining)
	}
}

func TestEmptyTrashDeletesConnectionMapsAndKeepsConnectionJobHistory(t *testing.T) {
	ctx := context.Background()
	client := enttest.Open(t, "sqlite3", "file:TestEmptyTrashDeletesConnectionMapsAndKeepsConnectionJobHistory?mode=memory&cache=shared&_pragma=foreign_keys(1)")
	defer client.Close()

	owner := client.User.Create().
		SetUsername("owner").
		SetPasswordHash("hash").
		SaveX(ctx)
	account := client.NoteConnectionAccount.Create().
		SetName("SiYuan").
		SetProvider("siyuan").
		SetUserID(owner.ID).
		SaveX(ctx)
	deleted := client.Note.Create().
		SetTitle("connected trash").
		SetIsDeleted(true).
		SetUserID(owner.ID).
		SaveX(ctx)
	h := NewHandler(client, nil)
	attachmentPath := filepath.Join(h.fs.GetUploadsDir("attachments"), "trash.txt")
	if err := h.fs.WriteFile(attachmentPath, []byte("trash attachment"), 0644); err != nil {
		t.Fatalf("write attachment fixture: %v", err)
	}
	client.Attachment.Create().
		SetFilename("trash.txt").
		SetFilePath(attachmentPath).
		SetFileSize(16).
		SetNoteID(deleted.ID).
		SetUserID(owner.ID).
		ExecX(ctx)
	client.Whiteboard.Create().
		SetTitle("trash board").
		SetSceneJSON("{}").
		SetNoteID(deleted.ID).
		SetUserID(owner.ID).
		ExecX(ctx)
	client.NoteConnectionItemMap.Create().
		SetProvider("siyuan").
		SetAccountID(account.ID).
		SetNoteID(deleted.ID).
		SetExternalID("remote-doc").
		ExecX(ctx)
	client.NoteConnectionJob.Create().
		SetProvider("siyuan").
		SetOperation("import").
		SetStatus("completed").
		SetUserID(owner.ID).
		SetAccountID(account.ID).
		SetNoteID(deleted.ID).
		ExecX(ctx)

	e := echo.New()
	req := httptest.NewRequest(http.MethodDelete, "/api/notes/trash", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.Set("user_id", owner.ID)

	if err := h.EmptyTrash(c); err != nil {
		t.Fatalf("EmptyTrash returned error: %v", err)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, rec.Code, rec.Body.String())
	}
	if got := client.NoteConnectionItemMap.Query().CountX(ctx); got != 0 {
		t.Fatalf("expected item maps to be deleted, got %d", got)
	}
	if got := client.Attachment.Query().CountX(ctx); got != 0 {
		t.Fatalf("expected attachments to be deleted, got %d", got)
	}
	if got := client.Whiteboard.Query().CountX(ctx); got != 0 {
		t.Fatalf("expected whiteboards to be deleted, got %d", got)
	}
	if exists, err := h.fs.Exists(attachmentPath); err != nil {
		t.Fatalf("check attachment fixture: %v", err)
	} else if exists {
		t.Fatal("expected attachment file to be deleted")
	}
	job := client.NoteConnectionJob.Query().OnlyX(ctx)
	if job.NoteID != nil {
		t.Fatalf("expected job note_id to be cleared, got %v", job.NoteID)
	}
}

func TestListAttachmentsReturnsEmptyArrayWhenNoAttachments(t *testing.T) {
	ctx := context.Background()
	client := enttest.Open(t, "sqlite3", "file:TestListAttachmentsReturnsEmptyArrayWhenNoAttachments?mode=memory&cache=shared&_pragma=foreign_keys(1)")
	defer client.Close()

	owner := client.User.Create().
		SetUsername("owner").
		SetPasswordHash("hash").
		SaveX(ctx)
	n := client.Note.Create().
		SetTitle("note").
		SetUserID(owner.ID).
		SaveX(ctx)

	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/api/notes/"+n.ID.String()+"/attachments", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.Set("user_id", owner.ID)
	c.SetParamNames("id")
	c.SetParamValues(n.ID.String())

	h := NewHandler(client, nil)
	if err := h.ListAttachments(c); err != nil {
		t.Fatalf("ListAttachments returned error: %v", err)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, rec.Code, rec.Body.String())
	}
	if rec.Body.String() != "[]\n" {
		t.Fatalf("expected empty JSON array, got %q", rec.Body.String())
	}
}

func TestNotePreviewProjection(t *testing.T) {
	ctx := t.Context()
	db := enttest.Open(t, "sqlite3", "file:projection?mode=memory&cache=shared&_pragma=foreign_keys(1)")
	defer db.Close()
	u := db.User.Create().SetUsername("owner").SetPasswordHash("hash").SaveX(ctx)
	body := strings.Repeat("文字", 500) + "Needleunique"
	db.Note.Create().SetTitle("long").SetUserID(u.ID).SetContent(body).SaveX(ctx)
	for _, mode := range []note.ProtectionMode{note.ProtectionModePassword, note.ProtectionModeEncrypted} {
		db.Note.Create().SetUserID(u.ID).SetProtectionMode(mode).SetContent("secret").SetEncryptedContent("cipher").SaveX(ctx)
	}
	h := &Handler{client: db}
	list := func(params string) []NoteWithTagsResponse {
		rec := httptest.NewRecorder()
		c := echo.New().NewContext(httptest.NewRequest("GET", "/notes?"+params, nil), rec)
		c.Set("user_id", u.ID)
		if err := h.ListNotes(c); err != nil || rec.Code != 200 {
			t.Fatalf("list: %v %s", err, rec.Body.String())
		}
		var data []NoteWithTagsResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &data); err != nil {
			t.Fatal(err)
		}
		return data
	}
	rows := list("view=summary")
	if len(rows) != 3 {
		t.Fatal(len(rows))
	}
	for _, r := range rows {
		if r.Preview == nil || r.Content != "" || r.EncryptedContent != "" || (r.Title == "long" && *r.Preview != strings.Repeat("文字", 96)) || (r.Title != "long" && (*r.Preview != "" || !r.ContentRedacted)) {
			t.Fatalf("bad projection: %+v", r)
		}
	}
	if r := list("view=summary&q=needleunique"); len(r) != 1 || !strings.Contains(*r[0].Preview, "Needleunique") {
		t.Fatal(r)
	}
	if r := list("title=long")[0]; r.Preview != nil || r.Content != body {
		t.Fatal("legacy list truncated")
	}
}
