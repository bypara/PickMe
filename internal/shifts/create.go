package shifts

import (
	"errors"
	"net/http"

	"github.com/bypara/PickMe/internal/adoptions"
	"github.com/bypara/PickMe/internal/auth"
	"github.com/bypara/PickMe/internal/httpapi"
	"github.com/jackc/pgx/v5"
)

func (h *handler) create(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Start string `json:"planned_start"`
		End   string `json:"planned_end"`
	}
	if !httpapi.ReadJSON(w, r, &input) {
		return
	}

	start, validStart := httpapi.ParseTime(input.Start)
	end, validEnd := httpapi.ParseTime(input.End)
	fields := make(map[string]string)
	if !validStart {
		fields["planned_start"] = "Укажите начало смены с часовым поясом."
	}
	if !validEnd {
		fields["planned_end"] = "Укажите конец смены с часовым поясом."
	} else if validStart && !end.After(start) {
		fields["planned_end"] = "Конец смены должен быть позже начала."
	}
	if len(fields) > 0 {
		httpapi.WriteFieldErrors(w, fields)
		return
	}
	userID, _ := auth.CurrentUser(r)
	var item shift
	ctx := r.Context()
	err := adoptions.WithSchedule(ctx, h.db, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
            WITH booking AS (
                INSERT INTO volunteer_shifts (user_id, planned_start, planned_end)
                SELECT $1, $2::timestamptz, $3 WHERE $2::timestamptz > now()
                RETURNING *
            )
            SELECT `+shiftColumns+`
            FROM booking s JOIN users u ON u.id = s.user_id`, userID, start, end)
		if err != nil {
			return err
		}
		item, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[shift])
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		httpapi.WriteFieldErrors(w, map[string]string{"planned_start": "Выберите время начала в будущем."})
	case err != nil:
		h.databaseError(w, err)
	default:
		item.PlannedStart = item.PlannedStart.In(start.Location())
		item.PlannedEnd = item.PlannedEnd.In(end.Location())
		httpapi.WriteJSON(w, http.StatusCreated, item)
	}
}
