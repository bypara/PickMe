package animals

import (
	"errors"
	"net/http"
	"time"

	"github.com/bypara/PickMe/internal/httpapi"
	"github.com/jackc/pgx/v5"
)

type careTask struct {
	ID              int64      `json:"id,string"`
	Title           string     `json:"title"`
	CreatedBy       int64      `json:"created_by,string"`
	CompletedBy     *int64     `json:"completed_by,string"`
	CompletedByName *string    `json:"completed_by_name"`
	CompletedAt     *time.Time `json:"completed_at"`
}

func (h *Handler) listCareTasks(w http.ResponseWriter, r *http.Request) {
	id, ok := readAnimalID(r)
	if !ok {
		animalNotFound(w)
		return
	}

	var day string
	err := h.db.QueryRow(r.Context(), `
        SELECT to_char(now() AT TIME ZONE 'Europe/Saratov', 'YYYY-MM-DD')
        FROM animals WHERE id = $1`, id).Scan(&day)
	if errors.Is(err, pgx.ErrNoRows) {
		animalNotFound(w)
		return
	}
	if err != nil {
		h.internalError(w, "read care day", err)
		return
	}

	// Берём отметки только за день из ответа, даже если между запросами наступила полночь.
	rows, err := h.db.Query(r.Context(), `
        SELECT t.id, t.title, t.created_by, c.user_id, u.full_name, c.completed_at
        FROM care_tasks t
        LEFT JOIN care_completions c ON c.task_id = t.id AND c.completed_on = $2::text::date
        LEFT JOIN users u ON u.id = c.user_id
        WHERE t.animal_id = $1 AND t.deleted_at IS NULL
        ORDER BY t.id`, id, day)
	if err != nil {
		h.internalError(w, "list care tasks", err)
		return
	}
	defer rows.Close()

	tasks := make([]careTask, 0)
	for rows.Next() {
		var task careTask
		if err := rows.Scan(&task.ID, &task.Title, &task.CreatedBy, &task.CompletedBy,
			&task.CompletedByName, &task.CompletedAt); err != nil {
			h.internalError(w, "scan care task", err)
			return
		}
		tasks = append(tasks, task)
	}
	if err := rows.Err(); err != nil {
		h.internalError(w, "read care tasks", err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, struct {
		Date  string     `json:"date"`
		Tasks []careTask `json:"tasks"`
	}{day, tasks})
}
