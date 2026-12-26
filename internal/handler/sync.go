package handler

import (
	"net/http"
	"time"

	"smarticky/ent"
	"smarticky/ent/note"
	notesvc "smarticky/internal/notes"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
)

// Stamps are opaque equality tokens, never ordered against device clocks.
func stamp(n *ent.Note) string { return n.UpdatedAt.UTC().Format(time.RFC3339Nano) }

type syncDocument struct {
	ID      uuid.UUID `json:"id"`
	Title   string    `json:"title"`
	Content string    `json:"content"`
	Version string    `json:"version"`
}

func document(n *ent.Note) syncDocument { return syncDocument{n.ID, n.Title, n.Content, stamp(n)} }

// SyncManifest deliberately includes only editable, ordinary notes. A missing
// key is not a deletion command: devices keep local copies out of circulation.
func (h *Handler) SyncManifest(c echo.Context) error {
	ctx := c.Request().Context()
	uid := c.Get("user_id").(int)
	u, err := h.client.User.Get(ctx, uid)
	if err != nil {
		return echo.ErrUnauthorized
	}
	rows, err := h.client.Note.Query().Where(note.UserIDEQ(uid), note.IsDeleted(false), note.ProtectionModeEQ(note.ProtectionModeNone)).Select(note.FieldID, note.FieldUpdatedAt).All(ctx)
	if err != nil {
		return err
	}
	versions := make(map[uuid.UUID]string, len(rows))
	for _, n := range rows {
		versions[n.ID] = stamp(n)
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.JSON(http.StatusOK, map[string]any{"user_id": uid, "created_at": u.CreatedAt.UTC(), "versions": versions})
}

func (h *Handler) SyncRead(c echo.Context) error {
	var req struct {
		IDs []uuid.UUID `json:"ids"`
	}
	if err := bindStrictJSON(c, &req); err != nil || len(req.IDs) == 0 || len(req.IDs) > 64 {
		return echo.ErrBadRequest
	}
	rows, err := h.client.Note.Query().Where(note.UserIDEQ(c.Get("user_id").(int)), note.IDIn(req.IDs...), note.IsDeleted(false), note.ProtectionModeEQ(note.ProtectionModeNone)).Select(note.FieldID, note.FieldTitle, note.FieldContent, note.FieldUpdatedAt).All(c.Request().Context())
	if err != nil {
		return err
	}
	out := make([]syncDocument, 0, len(rows))
	for _, n := range rows {
		out = append(out, document(n))
	}
	return c.JSON(http.StatusOK, out)
}

// SyncWrite compares and writes inside one SQLite transaction. A replay of
// an acknowledged body is a no-op, even if the original response was lost.
func (h *Handler) SyncWrite(c echo.Context) error {
	var req syncDocument
	if err := bindStrictJSON(c, &req); err != nil || req.ID == uuid.Nil {
		return echo.ErrBadRequest
	}
	ctx := c.Request().Context()
	uid := c.Get("user_id").(int)
	tx, err := h.client.Tx(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	n, err := tx.Note.Get(ctx, req.ID)
	var titles []string
	switch {
	case ent.IsNotFound(err):
		if req.Version != "" {
			return echo.ErrConflict
		}
		n, err = tx.Note.Create().SetID(req.ID).SetUserID(uid).SetTitle(req.Title).SetContent(req.Content).Save(ctx)
		titles = []string{req.Title}
	case err != nil:
		return err
	case n.UserID == nil || *n.UserID != uid || n.IsDeleted || n.ProtectionMode != note.ProtectionModeNone:
		return echo.ErrConflict
	case n.Title == req.Title && n.Content == req.Content:
		return c.JSON(http.StatusOK, document(n))
	case req.Version != stamp(n):
		return echo.ErrConflict
	default:
		if n.Title != req.Title {
			titles = []string{n.Title, req.Title}
		}
		n, err = n.Update().SetTitle(req.Title).SetContent(req.Content).Save(ctx)
	}
	if err != nil {
		return err
	}
	if err = notesvc.SyncChangedLinks(ctx, tx, uid, n, titles...); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	n.Unwrap()
	h.indexNoteBestEffort(ctx, n)
	return c.JSON(http.StatusOK, document(n))
}
