// Package volunteers обрабатывает вступление в команду и личное дело пользователя.
package volunteers

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/bypara/PickMe/internal/auth"
	"github.com/bypara/PickMe/internal/httpapi"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type handler struct {
	db     *pgxpool.Pool
	logger *slog.Logger
}

// RegisterRoutes ограничивает доступ к анкете и личному делу владельцем сессии.
func RegisterRoutes(mux *http.ServeMux, accounts *auth.Handler, db *pgxpool.Pool, logger *slog.Logger) {
	h := handler{db, logger}
	mux.Handle("POST /api/me/volunteer-application", accounts.Protected(h.apply))
	mux.Handle("GET /api/me/profile", accounts.Protected(h.profile))
}

func (h *handler) apply(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Motivation string `json:"motivation"`
		Experience string `json:"experience"`
		AboutMe    string `json:"about_me"`
	}
	if !httpapi.ReadJSON(w, r, &input) {
		return
	}
	fields := make(map[string]string)
	input.Motivation = httpapi.Answer(fields, "motivation", input.Motivation)
	input.Experience = httpapi.Answer(fields, "experience", input.Experience)
	input.AboutMe = httpapi.Answer(fields, "about_me", input.AboutMe)
	if len(fields) > 0 {
		httpapi.WriteFieldErrors(w, fields)
		return
	}
	userID, _ := auth.CurrentUser(r)
	// Условный UPDATE исключает повторное одобрение. Анкета и история сохраняются атомарно.
	var approved time.Time
	err := h.db.QueryRow(r.Context(), `
        WITH promoted AS (
            UPDATE users SET role = 'volunteer' WHERE id = $1 AND role = 'visitor' RETURNING id
        )
        INSERT INTO volunteer_applications (user_id, motivation, experience, about_me)
        SELECT id, $2, $3, $4 FROM promoted RETURNING approved_at`,
		userID, input.Motivation, input.Experience, input.AboutMe).Scan(&approved)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		httpapi.WriteError(w, 409, "already_volunteer", "Вы уже волонтёр.")
	case err != nil:
		h.internalError(w, err)
	default:
		httpapi.WriteJSON(w, http.StatusCreated, map[string]any{"role": "volunteer", "approved_at": approved.UTC()})
	}
}

func (h *handler) profile(w http.ResponseWriter, r *http.Request) {
	userID, _ := auth.CurrentUser(r)
	// Считаем показатели по первичным записям в одном снимке БД.
	var profile json.RawMessage
	err := h.db.QueryRow(r.Context(), `
        SELECT jsonb_build_object(
            'id', u.id::text, 'full_name', coalesce(u.full_name,''), 'email', u.email,
            'role', u.role, 'created_at', u.created_at,
            'application', to_jsonb(v) - 'user_id',
            'volunteer_since', (SELECT min(changed_at) FROM user_role_history WHERE user_id = u.id AND role = 'volunteer'),
            'role_history', (SELECT jsonb_agg(jsonb_build_object('role', role, 'changed_at', changed_at) ORDER BY id)
                             FROM user_role_history WHERE user_id = u.id),
            'stats', jsonb_build_object(
                'completed_shifts', count(s.checked_out_at),
                'missed_shifts', count(*) FILTER (WHERE s.planned_end <= now() AND s.checked_in_at IS NULL AND s.cancelled_at IS NULL),
                'worked_minutes', floor(coalesce(sum(extract(epoch FROM s.checked_out_at - s.checked_in_at)), 0) / 60),
                'care_completions', (SELECT count(*) FROM care_completions WHERE user_id = u.id),
                'processed_requests', (SELECT count(*) FROM adoption_requests ar
                    JOIN volunteer_shifts vs ON vs.id = ar.shift_id WHERE vs.user_id = u.id
                    AND ar.status IN ('adopted', 'not_adopted', 'rejected')),
                'adopted_animals', (SELECT count(*) FROM adoption_requests ar
                    JOIN volunteer_shifts vs ON vs.id = ar.shift_id WHERE vs.user_id = u.id AND ar.status = 'adopted')
            )
        )
        FROM users u LEFT JOIN volunteer_applications v ON v.user_id = u.id
        LEFT JOIN volunteer_shifts s ON s.user_id = u.id
        WHERE u.id = $1 GROUP BY u.id, v.user_id`, userID).Scan(&profile)
	if err != nil {
		h.internalError(w, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, profile)
}

func (h *handler) internalError(w http.ResponseWriter, err error) {
	h.logger.Error("volunteer profile failed", "error", err)
	httpapi.WriteError(w, http.StatusInternalServerError, "internal_error", "Не удалось выполнить запрос. Попробуйте позже.")
}
