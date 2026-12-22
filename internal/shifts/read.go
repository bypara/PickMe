package shifts

import (
	"net/http"
	"time"

	"github.com/bypara/PickMe/internal/httpapi"
	"github.com/jackc/pgx/v5"
)

type shift struct {
	ID           int64      `json:"id,string"`
	UserID       int64      `json:"user_id,string"`
	FullName     string     `json:"full_name"`
	PlannedStart time.Time  `json:"planned_start"`
	PlannedEnd   time.Time  `json:"planned_end"`
	CheckedInAt  *time.Time `json:"checked_in_at"`
	CheckedOutAt *time.Time `json:"checked_out_at"`
	CancelledAt  *time.Time `json:"cancelled_at"`
	Status       string     `json:"status"`
}

// Пропуск определяется при чтении. Начатую смену можно закрыть и после планового конца.
const shiftColumns = `
    s.id, s.user_id, coalesce(u.full_name, ''), s.planned_start, s.planned_end,
    s.checked_in_at, s.checked_out_at, s.cancelled_at,
    CASE
        WHEN s.cancelled_at IS NOT NULL THEN 'cancelled'
        WHEN s.checked_out_at IS NOT NULL THEN 'completed'
        WHEN s.checked_in_at IS NOT NULL THEN 'active'
        WHEN s.planned_end <= now() THEN 'missed'
        ELSE 'planned'
    END`

func (h *handler) list(w http.ResponseWriter, r *http.Request) {
	loc, ok := httpapi.UserLocation(w, r)
	if !ok {
		return
	}
	query := r.URL.Query()
	start, end, ok := dateRange(query.Get("from"), query.Get("to"), time.Now().In(loc))
	if !ok {
		httpapi.WriteFieldErrors(w, map[string]string{
			"from": "Укажите начало и конец периода в формате ГГГГ-ММ-ДД. Конец не может быть раньше начала.",
		})
		return
	}

	// Включаем смены, начавшиеся до полуночи и продолжающиеся в выбранный день.
	rows, err := h.db.Query(r.Context(), `
        SELECT `+shiftColumns+`
        FROM volunteer_shifts s JOIN users u ON u.id = s.user_id
        WHERE s.planned_start < $2 AND s.planned_end > $1
        ORDER BY s.planned_start, s.id`, start, end)
	if err != nil {
		h.databaseError(w, err)
		return
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[shift])
	if err != nil {
		h.databaseError(w, err)
		return
	}
	for i := range items {
		item := &items[i]
		item.PlannedStart = item.PlannedStart.In(loc)
		item.PlannedEnd = item.PlannedEnd.In(loc)
		for _, stamp := range []*time.Time{item.CheckedInAt, item.CheckedOutAt, item.CancelledAt} {
			if stamp != nil {
				*stamp = stamp.In(loc)
			}
		}
	}
	httpapi.WriteJSON(w, http.StatusOK, items)
}

func dateRange(from, to string, now time.Time) (time.Time, time.Time, bool) {
	loc := now.Location()
	if from == "" && to == "" {
		today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
		return today, today.AddDate(0, 0, 7), true
	}
	start, startErr := time.ParseInLocation(time.DateOnly, from, loc)
	last, endErr := time.ParseInLocation(time.DateOnly, to, loc)
	if startErr != nil || endErr != nil || start.Year() < 1 || last.Before(start) {
		return time.Time{}, time.Time{}, false
	}
	// Следующая местная полночь может наступить через 23 или 25 часов.
	return start, last.AddDate(0, 0, 1), true
}
