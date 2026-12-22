package adoptions

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/bypara/PickMe/internal/auth"
	"github.com/bypara/PickMe/internal/httpapi"
	"github.com/jackc/pgx/v5"
)

// В общей очереди нет контактов и ответов из анкеты посетителя.
type summary struct {
	ID              int64     `json:"id,string"`
	AnimalID        int64     `json:"animal_id,string"`
	AnimalName      string    `json:"animal_name"`
	AnimalStatus    string    `json:"animal_status"`
	VisitAt         time.Time `json:"visit_at"`
	Status          string    `json:"status"`
	VolunteerName   *string   `json:"volunteer_name"`
	Reason          string    `json:"reason,omitempty"`
	NeedsReschedule bool      `json:"needs_reschedule"`
}

const columns = `r.id, a.id, a.name, a.status, r.visit_at, r.status, v.full_name, r.reason,
    ((r.status = 'pending' AND r.visit_at <= now() + interval '1 hour')
        OR (r.status = 'assigned' AND r.visit_at <= now()))`
const joins = `
    FROM adoption_requests r JOIN animals a ON a.id = r.animal_id
    LEFT JOIN volunteer_shifts s ON s.id = r.shift_id
    LEFT JOIN users v ON v.id = s.user_id`

func (h *handler) mine(w http.ResponseWriter, r *http.Request) {
	h.list(w, r, "r.applicant_id = $1")
}

func (h *handler) inbox(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Query().Get("view") {
	case "", "assigned":
		h.list(w, r, "s.user_id = $1 AND r.status IN ('assigned','approved','ready')")
	case "queue":
		h.list(w, r, "r.applicant_id <> $1 AND r.status = 'pending' AND r.visit_at > now()")
	case "completed":
		h.list(w, r, "s.user_id = $1 AND r.status IN ('adopted','not_adopted','cancelled','rejected')")
	default:
		httpapi.WriteFieldErrors(w, map[string]string{"view": "Выберите assigned, queue или completed."})
	}
}

func (h *handler) list(w http.ResponseWriter, r *http.Request, filter string) {
	userID, _ := auth.CurrentUser(r)
	rows, err := h.db.Query(r.Context(), "SELECT "+columns+joins+" WHERE "+filter+" ORDER BY r.visit_at, r.id", userID)
	if err != nil {
		h.failure(w, err)
		return
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[summary])
	if err != nil {
		h.failure(w, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, items)
}

func (h *handler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := httpapi.PathID(r)
	if !ok {
		h.failure(w, pgx.ErrNoRows)
		return
	}
	h.detail(w, r, id, http.StatusOK)
}

func (h *handler) detail(w http.ResponseWriter, r *http.Request, id int64, status int) {
	userID, _ := auth.CurrentUser(r)
	var item struct {
		summary
		ApplicantName string          `json:"applicant_name"`
		Email         string          `json:"email"`
		Motivation    string          `json:"motivation"`
		AboutMe       string          `json:"about_me"`
		CreatedAt     time.Time       `json:"created_at"`
		History       json.RawMessage `json:"history"`
	}
	err := h.db.QueryRow(r.Context(), `SELECT `+columns+`,
        coalesce(u.full_name,''),u.email,r.motivation,r.about_me,r.created_at,
        (SELECT jsonb_agg(jsonb_build_object(
            'status', e.status, 'visit_at', e.visit_at, 'changed_at', e.changed_at,
            'reason', e.reason, 'volunteer_name', worker.full_name) ORDER BY e.id)
         FROM adoption_request_history e LEFT JOIN volunteer_shifts old ON old.id = e.shift_id
         LEFT JOIN users worker ON worker.id = old.user_id WHERE e.request_id = r.id)
        `+joins+` JOIN users u ON u.id = r.applicant_id
        WHERE r.id = $1 AND (r.applicant_id = $2 OR (s.user_id = $2 AND v.role = 'volunteer'))`, id, userID).Scan(
		&item.ID, &item.AnimalID, &item.AnimalName, &item.AnimalStatus, &item.VisitAt, &item.Status,
		&item.VolunteerName, &item.Reason, &item.NeedsReschedule, &item.ApplicantName, &item.Email, &item.Motivation,
		&item.AboutMe, &item.CreatedAt, &item.History)
	if err != nil {
		h.failure(w, err)
		return
	}
	httpapi.WriteJSON(w, status, item)
}
