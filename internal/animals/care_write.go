package animals

import (
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/bypara/PickMe/internal/auth"
	"github.com/bypara/PickMe/internal/httpapi"
	"github.com/jackc/pgx/v5"
)

func (h *Handler) createCareTask(w http.ResponseWriter, r *http.Request) {
	animalID, ok := readAnimalID(r)
	if !ok {
		animalNotFound(w)
		return
	}
	var input struct {
		Title string `json:"title"`
	}
	if !httpapi.ReadJSON(w, r, &input) {
		return
	}
	title := strings.TrimSpace(input.Title)
	if title == "" || utf8.RuneCountInString(title) > 120 || strings.ContainsRune(title, 0) {
		httpapi.WriteFieldErrors(w, map[string]string{"title": "Укажите название от 1 до 120 символов."})
		return
	}
	userID, _ := auth.CurrentUser(r)
	task := careTask{Title: title, CreatedBy: userID}
	err := h.db.QueryRow(r.Context(), `
        INSERT INTO care_tasks (animal_id, title, created_by)
        SELECT id, $2, $3 FROM animals WHERE id = $1
        RETURNING id`, animalID, title, userID).Scan(&task.ID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		animalNotFound(w)
	case err != nil:
		h.internalError(w, "create care task", err)
	default:
		httpapi.WriteJSON(w, http.StatusCreated, task)
	}
}

func careTaskNotFound(w http.ResponseWriter) {
	httpapi.WriteError(w, http.StatusNotFound, "care_task_not_found", "Задача не найдена.")
}

func (h *Handler) deleteCareTask(w http.ResponseWriter, r *http.Request) {
	taskID, ok := httpapi.PathID(r)
	if !ok {
		careTaskNotFound(w)
		return
	}
	userID, _ := auth.CurrentUser(r)
	// Скрываем задачу вместе с будущими повторениями, сохраняя прошлые отметки.
	result, err := h.db.Exec(r.Context(), `
        UPDATE care_tasks SET deleted_at = now()
        WHERE id = $1 AND created_by = $2 AND deleted_at IS NULL`, taskID, userID)
	switch {
	case err != nil:
		h.internalError(w, "delete care task", err)
	case result.RowsAffected() == 0:
		careTaskNotFound(w)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

var errOtherVolunteer = errors.New("care task completed by another volunteer")

func (h *Handler) changeCompletion(w http.ResponseWriter, r *http.Request) {
	taskID, ok := httpapi.PathID(r)
	if !ok {
		careTaskNotFound(w)
		return
	}
	loc, ok := httpapi.UserLocation(w, r)
	if !ok {
		return
	}
	// Берём дату и время из одного момента, чтобы отметка попала в правильный день на границе суток.
	now := time.Now()
	day := now.In(loc).Format(time.DateOnly)
	ctx := r.Context()
	userID, _ := auth.CurrentUser(r)
	err := pgx.BeginFunc(ctx, h.db, func(tx pgx.Tx) error {
		// Блокировка общей задачи упорядочивает отметки и удаление даже при пустом чек-листе.
		if err := tx.QueryRow(ctx, `
            SELECT id FROM care_tasks WHERE id = $1 AND deleted_at IS NULL
            FOR UPDATE`, taskID).Scan(&taskID); err != nil {
			return err
		}

		var owner int64
		err := tx.QueryRow(ctx, `
            SELECT user_id FROM care_completions
            WHERE task_id = $1 AND completed_on = $2::text::date`,
			taskID, day).Scan(&owner)
		if errors.Is(err, pgx.ErrNoRows) {
			if r.Method == http.MethodDelete {
				return nil
			}
			_, err = tx.Exec(ctx, `
                INSERT INTO care_completions (task_id, user_id, completed_at, completed_on)
                VALUES ($1, $2, $3, $4::text::date)`, taskID, userID, now, day)
			return err
		}
		if err != nil {
			return err
		}
		if owner != userID {
			return errOtherVolunteer
		}
		if r.Method == http.MethodPut {
			return nil
		}
		_, err = tx.Exec(ctx, `
            DELETE FROM care_completions
            WHERE task_id = $1 AND completed_on = $2::text::date`, taskID, day)
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		careTaskNotFound(w)
	case errors.Is(err, errOtherVolunteer):
		httpapi.WriteError(w, http.StatusConflict, "already_completed", "Задачу уже выполнил другой волонтёр.")
	case err != nil:
		h.internalError(w, "change care completion", err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
