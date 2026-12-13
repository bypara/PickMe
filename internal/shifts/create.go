package shifts

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/bypara/PickMe/internal/auth"
	"github.com/bypara/PickMe/internal/httpapi"
	"github.com/jackc/pgx/v5"
)

func parseShiftTime(value string) (time.Time, bool) {
	stamp, err := time.Parse(time.RFC3339, value)
	if err != nil || stamp.Year() < 1 || stamp.UTC().Year() > 9999 {
		return time.Time{}, false
	}
	// time.Parse допускает смещение +24:00 и нормализует 60 минут в следующий час.
	// Такие значения нельзя корректно вернуть в JSON в исходном часовом поясе.
	if !strings.HasSuffix(value, "Z") {
		zone := value[len(value)-6:]
		if zone[1:3] > "23" || zone[4:] > "59" {
			return time.Time{}, false
		}
	}
	return stamp.Truncate(time.Microsecond), true
}

func (h *handler) create(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Start string `json:"planned_start"`
		End   string `json:"planned_end"`
	}
	if !httpapi.ReadJSON(w, r, &input) {
		return
	}

	start, validStart := parseShiftTime(input.Start)
	end, validEnd := parseShiftTime(input.End)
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
	// Две одновременные вставки в GiST могут взаимно ждать проверки пересечений.
	// Блокируем запись одного волонтёра до вставки, остальные записываются параллельно.
	rows, err := h.db.Query(r.Context(), `
        WITH volunteer AS (
            SELECT id, full_name FROM users WHERE id = $1 FOR NO KEY UPDATE
        ), booking AS (
            INSERT INTO volunteer_shifts (user_id, planned_start, planned_end)
            SELECT id, $2::timestamptz, $3 FROM volunteer WHERE $2::timestamptz > now()
            RETURNING *
        )
        SELECT `+shiftColumns+`
        FROM booking s JOIN volunteer u ON u.id = s.user_id`, userID, start, end)
	if err != nil {
		h.databaseError(w, err)
		return
	}
	item, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[shift])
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
