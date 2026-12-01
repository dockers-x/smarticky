package handler

import (
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"smarticky/ent"
	"smarticky/ent/note"
	notesvc "smarticky/internal/notes"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"go.uber.org/zap"
)

const quickNoteLimit = 20

// FindNotesQuickly returns metadata for a title search or an ordered list of recent notes.
func (h *Handler) FindNotesQuickly(c echo.Context) error {
	userID := c.Get("user_id").(int)
	ctx := c.Request().Context()
	query := h.client.Note.Query().Where(note.UserIDEQ(userID), note.IsDeleted(false))
	selectNoteMetadata(query)

	result := make([]NoteMetadataResponse, 0)
	var recentIDs []uuid.UUID
	if text := strings.TrimSpace(c.QueryParam("q")); text != "" {
		if utf8.RuneCountInString(text) > notesvc.MaxTitleLen {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "query too long"})
		}
		query.Where(note.Or(note.TitleContainsFold(text), note.DailyDateEQ(text))).
			Order(ent.Desc(note.FieldUpdatedAt), note.ByID()).Limit(quickNoteLimit)
	} else {
		seen := make(map[uuid.UUID]struct{})
		for raw := range strings.SplitSeq(c.QueryParam("ids"), ",") {
			id, err := uuid.Parse(raw)
			if err != nil {
				continue
			}
			if _, exists := seen[id]; exists {
				continue
			}
			seen[id] = struct{}{}
			recentIDs = append(recentIDs, id)
			if len(recentIDs) == quickNoteLimit {
				break
			}
		}
		if len(recentIDs) == 0 {
			return c.JSON(http.StatusOK, result)
		}
		query.Where(note.IDIn(recentIDs...))
	}

	rows, err := query.All(ctx)
	if err != nil {
		zap.L().Warn("Failed to look up note metadata", zap.Error(err))
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to look up notes"})
	}
	if len(recentIDs) == 0 {
		for _, row := range rows {
			result = append(result, noteMetadata(row))
		}
	} else {
		byID := make(map[uuid.UUID]*ent.Note, len(rows))
		for _, row := range rows {
			byID[row.ID] = row
		}
		for _, id := range recentIDs {
			if row := byID[id]; row != nil {
				result = append(result, noteMetadata(row))
			}
		}
	}
	return c.JSON(http.StatusOK, result)
}

// OpenDailyNote uses the civil date selected in the account's calendar.
func (h *Handler) OpenDailyNote(c echo.Context) error {
	date := c.Param("date")
	day, err := time.Parse(time.DateOnly, date)
	if err != nil || day.Year() < 1 || day.Format(time.DateOnly) != date {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid daily note date"})
	}
	userID := c.Get("user_id").(int)
	ctx := c.Request().Context()
	tx, err := h.client.Tx(ctx)
	if err != nil {
		return dailyNoteError(c, err)
	}
	defer tx.Rollback()

	row, err := tx.Note.Query().Where(note.UserIDEQ(userID), note.DailyDateEQ(date)).WithTags().Only(ctx)
	if err == nil {
		if row.IsDeleted {
			return c.JSON(http.StatusConflict, map[string]string{"error": "daily note is in trash"})
		}
		return c.JSON(http.StatusOK, NoteWithTagsResponse{NoteResponse: noteToResponse(row, false), Tags: row.Edges.Tags})
	}
	if !ent.IsNotFound(err) {
		return dailyNoteError(c, err)
	}

	row, err = tx.Note.Create().SetUserID(userID).SetTitle(date).SetDailyDate(date).Save(ctx)
	if err != nil {
		return dailyNoteError(c, err)
	}
	if err := notesvc.SyncChangedLinks(ctx, tx, userID, row, row.Title); err != nil {
		return dailyNoteError(c, err)
	}
	if err := tx.Commit(); err != nil {
		return dailyNoteError(c, err)
	}
	row.Unwrap()
	h.indexNoteBestEffort(ctx, row)
	return c.JSON(http.StatusCreated, noteToResponse(row, false))
}

func dailyNoteError(c echo.Context, err error) error {
	zap.L().Warn("Failed to open daily note", zap.Error(err))
	return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to open daily note"})
}
