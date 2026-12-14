package shifts

import (
	"net/http"

	"github.com/bypara/PickMe/internal/adoptions"
	"github.com/bypara/PickMe/internal/auth"
	"github.com/bypara/PickMe/internal/httpapi"
	"github.com/jackc/pgx/v5"
)

func (h *handler) checkIn(w http.ResponseWriter, r *http.Request) {
	h.change(w, r, `
        UPDATE volunteer_shifts SET checked_in_at = coalesce(checked_in_at, now())
        WHERE id = $1 AND user_id = $2 AND cancelled_at IS NULL AND checked_out_at IS NULL
          AND (checked_in_at IS NOT NULL OR (planned_start <= now() AND planned_end > now()))`,
		"Начать смену можно только в запланированный интервал.")
}

func (h *handler) checkOut(w http.ResponseWriter, r *http.Request) {
	h.change(w, r, `
        UPDATE volunteer_shifts SET checked_out_at = coalesce(checked_out_at, now())
        WHERE id = $1 AND user_id = $2 AND checked_in_at <= now()`,
		"Завершить можно только начатую смену.")
}

func (h *handler) cancel(w http.ResponseWriter, r *http.Request) {
	h.change(w, r, `
        UPDATE volunteer_shifts SET cancelled_at = coalesce(cancelled_at, now())
        WHERE id = $1 AND user_id = $2 AND checked_in_at IS NULL
          AND (cancelled_at IS NOT NULL OR planned_start > now())`,
		"Отменить можно только будущую смену.")
}

// Проверка владельца и переход состояния выполняются одним UPDATE.
// При повторной отправке coalesce сохраняет время первой успешной отметки.
func (h *handler) change(w http.ResponseWriter, r *http.Request, query, message string) {
	id, ok := httpapi.PathID(r)
	if !ok {
		shiftNotFound(w)
		return
	}
	userID, _ := auth.CurrentUser(r)
	var changed bool
	err := adoptions.WithSchedule(r.Context(), h.db, func(tx pgx.Tx) error {
		result, err := tx.Exec(r.Context(), query, id, userID)
		changed = result.RowsAffected() == 1
		return err
	})
	if err != nil {
		h.databaseError(w, err)
		return
	}
	if changed {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	var owned bool
	err = h.db.QueryRow(r.Context(), `
        SELECT EXISTS (SELECT 1 FROM volunteer_shifts WHERE id = $1 AND user_id = $2)`,
		id, userID).Scan(&owned)
	switch {
	case err != nil:
		h.databaseError(w, err)
	case !owned:
		shiftNotFound(w)
	default:
		httpapi.WriteError(w, http.StatusConflict, "invalid_shift_state", message)
	}
}

func shiftNotFound(w http.ResponseWriter) {
	httpapi.WriteError(w, http.StatusNotFound, "shift_not_found", "Смена не найдена.")
}
