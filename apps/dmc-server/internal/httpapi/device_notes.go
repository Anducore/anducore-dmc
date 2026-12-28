package httpapi

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/auth"
	storegen "github.com/superard/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
)

const maxDeviceNoteContentRunes = 4000

type deviceNoteRequest struct {
	Content string `json:"content"`
}

type deviceNoteResponse struct {
	ID                   string `json:"id"`
	DeviceID             string `json:"device_id"`
	Content              string `json:"content"`
	CreatedByUserID      string `json:"created_by_user_id"`
	CreatedByUsername    string `json:"created_by_username"`
	CreatedByDisplayName string `json:"created_by_display_name"`
	UpdatedByUserID      string `json:"updated_by_user_id,omitempty"`
	UpdatedByUsername    string `json:"updated_by_username,omitempty"`
	UpdatedByDisplayName string `json:"updated_by_display_name,omitempty"`
	CreatedAt            int64  `json:"created_at"`
	UpdatedAt            int64  `json:"updated_at"`
}

func validateDeviceNoteContent(content string) (string, string, string) {
	content = strings.TrimSpace(content)
	if content == "" {
		return "", "empty_note", "a anotação não pode estar vazia"
	}
	if utf8.RuneCountInString(content) > maxDeviceNoteContentRunes {
		return "", "note_too_long", "a anotação excede o limite de 4000 caracteres"
	}
	return content, "", ""
}

func newDeviceNoteResponse(id, deviceID, content, createdByUserID, createdByUsername, createdByDisplayName string, updatedByUserID, updatedByUsername, updatedByDisplayName sql.NullString, createdAt, updatedAt int64) deviceNoteResponse {
	response := deviceNoteResponse{
		ID:                   id,
		DeviceID:             deviceID,
		Content:              content,
		CreatedByUserID:      createdByUserID,
		CreatedByUsername:    createdByUsername,
		CreatedByDisplayName: createdByDisplayName,
		CreatedAt:            createdAt,
		UpdatedAt:            updatedAt,
	}
	if updatedByUserID.Valid {
		response.UpdatedByUserID = updatedByUserID.String
	}
	if updatedByUsername.Valid {
		response.UpdatedByUsername = updatedByUsername.String
	}
	if updatedByDisplayName.Valid {
		response.UpdatedByDisplayName = updatedByDisplayName.String
	}
	return response
}

func newDeviceNoteResponseFromRow(row storegen.ListDeviceNotesRow) deviceNoteResponse {
	return newDeviceNoteResponse(row.ID, row.DeviceID, row.Content, row.CreatedByUserID, row.CreatedByUsername, row.CreatedByDisplayName, row.UpdatedByUserID, row.UpdatedByUsername, row.UpdatedByDisplayName, row.CreatedAt, row.UpdatedAt)
}

func newDeviceNoteResponseFromDetails(row storegen.GetDeviceNoteDetailsByIDRow) deviceNoteResponse {
	return newDeviceNoteResponse(row.ID, row.DeviceID, row.Content, row.CreatedByUserID, row.CreatedByUsername, row.CreatedByDisplayName, row.UpdatedByUserID, row.UpdatedByUsername, row.UpdatedByDisplayName, row.CreatedAt, row.UpdatedAt)
}

func canWriteDeviceNotes(role string) bool {
	return hasFullAccessRole(role) || role == "operator"
}

func canModifyDeviceNote(user storegen.User, note storegen.DeviceNote) bool {
	return hasFullAccessRole(user.Role) || (user.Role == "operator" && note.CreatedByUserID == user.ID)
}

func (s *Server) deviceExistsForNotes(w http.ResponseWriter, r *http.Request, deviceID string) bool {
	_, err := s.queries.GetDeviceByID(r.Context(), deviceID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "device_not_found", "dispositivo não encontrado")
		return false
	}
	if err != nil {
		s.logger.Error("consultar dispositivo para anotações", "device_id", deviceID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return false
	}
	return true
}

func (s *Server) handleListDeviceNotes(w http.ResponseWriter, r *http.Request) {
	deviceID := chi.URLParam(r, "id")
	if !s.deviceExistsForNotes(w, r, deviceID) {
		return
	}
	rows, err := s.queries.ListDeviceNotes(r.Context(), storegen.ListDeviceNotesParams{
		DeviceID: deviceID, LimitCount: queryLimit(r, 100, 200),
	})
	if err != nil {
		s.logger.Error("listar anotações do dispositivo", "device_id", deviceID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	notes := make([]deviceNoteResponse, 0, len(rows))
	for _, row := range rows {
		notes = append(notes, newDeviceNoteResponseFromRow(row))
	}
	writeJSON(w, http.StatusOK, map[string]any{"notes": notes})
}

func (s *Server) handleCreateDeviceNote(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	if !canWriteDeviceNotes(current.User.Role) {
		writeError(w, http.StatusForbidden, "forbidden", "permissão insuficiente para criar anotações")
		return
	}
	deviceID := chi.URLParam(r, "id")
	if !s.deviceExistsForNotes(w, r, deviceID) {
		return
	}
	var request deviceNoteRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	content, code, message := validateDeviceNoteContent(request.Content)
	if code != "" {
		writeError(w, http.StatusBadRequest, code, message)
		return
	}
	noteID, err := auth.NewID("note")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	now := time.Now().UnixMilli()
	note, err := s.queries.CreateDeviceNote(r.Context(), storegen.CreateDeviceNoteParams{
		ID: noteID, DeviceID: deviceID, Content: content, CreatedByUserID: current.User.ID,
		UpdatedByUserID: nullString(""), CreatedAt: now, UpdatedAt: now,
	})
	if err != nil {
		s.logger.Error("criar anotação do dispositivo", "device_id", deviceID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.audit(r.Context(), nullString(current.User.ID), "device.note_created", "device", deviceID, map[string]any{"note_id": note.ID}, requestIP(r))
	writeJSON(w, http.StatusCreated, map[string]any{"note": newDeviceNoteResponse(note.ID, note.DeviceID, note.Content, note.CreatedByUserID, current.User.Username, current.User.DisplayName, nullString(""), nullString(""), nullString(""), note.CreatedAt, note.UpdatedAt)})
}

func (s *Server) loadDeviceNoteForModification(w http.ResponseWriter, r *http.Request, deviceID, noteID string) (storegen.DeviceNote, bool) {
	note, err := s.queries.GetDeviceNoteByID(r.Context(), storegen.GetDeviceNoteByIDParams{ID: noteID, DeviceID: deviceID})
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "note_not_found", "anotação não encontrada")
		return storegen.DeviceNote{}, false
	}
	if err != nil {
		s.logger.Error("consultar anotação do dispositivo", "device_id", deviceID, "note_id", noteID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return storegen.DeviceNote{}, false
	}
	current, _ := currentAuth(r)
	if !canWriteDeviceNotes(current.User.Role) || !canModifyDeviceNote(current.User, note) {
		writeError(w, http.StatusForbidden, "forbidden", "permissão insuficiente para alterar esta anotação")
		return storegen.DeviceNote{}, false
	}
	return note, true
}

func (s *Server) handleUpdateDeviceNote(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	deviceID := chi.URLParam(r, "id")
	noteID := chi.URLParam(r, "noteId")
	note, ok := s.loadDeviceNoteForModification(w, r, deviceID, noteID)
	if !ok {
		return
	}
	var request deviceNoteRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	content, code, message := validateDeviceNoteContent(request.Content)
	if code != "" {
		writeError(w, http.StatusBadRequest, code, message)
		return
	}
	now := time.Now().UnixMilli()
	rows, err := s.queries.UpdateDeviceNote(r.Context(), storegen.UpdateDeviceNoteParams{
		Content: content, UpdatedByUserID: nullString(current.User.ID), UpdatedAt: now, ID: note.ID, DeviceID: deviceID,
	})
	if err != nil {
		s.logger.Error("atualizar anotação do dispositivo", "device_id", deviceID, "note_id", note.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if rows == 0 {
		writeError(w, http.StatusNotFound, "note_not_found", "anotação não encontrada")
		return
	}
	details, err := s.queries.GetDeviceNoteDetailsByID(r.Context(), storegen.GetDeviceNoteDetailsByIDParams{ID: note.ID, DeviceID: deviceID})
	if err != nil {
		s.logger.Error("consultar anotação atualizada", "device_id", deviceID, "note_id", note.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.audit(r.Context(), nullString(current.User.ID), "device.note_updated", "device", deviceID, map[string]any{"note_id": note.ID}, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"note": newDeviceNoteResponseFromDetails(details)})
}

func (s *Server) handleDeleteDeviceNote(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	deviceID := chi.URLParam(r, "id")
	noteID := chi.URLParam(r, "noteId")
	note, ok := s.loadDeviceNoteForModification(w, r, deviceID, noteID)
	if !ok {
		return
	}
	rows, err := s.queries.DeleteDeviceNote(r.Context(), storegen.DeleteDeviceNoteParams{ID: note.ID, DeviceID: deviceID})
	if err != nil {
		s.logger.Error("excluir anotação do dispositivo", "device_id", deviceID, "note_id", note.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if rows == 0 {
		writeError(w, http.StatusNotFound, "note_not_found", "anotação não encontrada")
		return
	}
	s.audit(r.Context(), nullString(current.User.ID), "device.note_deleted", "device", deviceID, map[string]any{"note_id": note.ID}, requestIP(r))
	w.WriteHeader(http.StatusNoContent)
}
