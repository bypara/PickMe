package adoptions

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/bypara/PickMe/internal/auth"
	"github.com/bypara/PickMe/internal/httpapi"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type handler struct {
	db     *pgxpool.Pool
	logger *slog.Logger
}

// RegisterRoutes разделяет личные заявки посетителя и очередь дежурных.
func RegisterRoutes(mux *http.ServeMux, accounts *auth.Handler, db *pgxpool.Pool, logger *slog.Logger) {
	h := handler{db, logger}
	mux.Handle("POST /api/animals/{id}/adoption-requests", accounts.Protected(h.create))
	mux.Handle("GET /api/me/adoption-requests", accounts.Protected(h.mine))
	mux.Handle("GET /api/volunteer/adoption-requests", accounts.Volunteer(h.inbox))
	mux.Handle("GET /api/adoption-requests/{id}", accounts.Protected(h.get))
	for _, action := range []string{"cancel", "reschedule"} {
		mux.Handle("POST /api/adoption-requests/{id}/"+action, accounts.Protected(h.change(action)))
	}
	for _, action := range []string{"claim", "approve", "reject", "ready", "adopted", "not-adopted"} {
		mux.Handle("POST /api/adoption-requests/{id}/"+action, accounts.Volunteer(h.change(action)))
	}
}

var (
	errUnavailable = errors.New("animal unavailable")
	errState       = errors.New("invalid request state")
	errShift       = errors.New("no covering shift")
	errVisit       = errors.New("visit must be in the future")
)

func (h *handler) failure(w http.ResponseWriter, err error) {
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		httpapi.WriteError(w, http.StatusNotFound, "request_not_found", "Заявка не найдена.")
	case errors.Is(err, errUnavailable):
		httpapi.WriteError(w, http.StatusConflict, "animal_unavailable", "Животное уже забронировано или передано.")
	case errors.Is(err, errState):
		httpapi.WriteError(w, http.StatusConflict, "invalid_request_state", "Обновите заявку. Это действие сейчас недоступно.")
	case errors.Is(err, errShift):
		httpapi.WriteError(w, http.StatusConflict, "shift_required", "У вас нет подходящей смены на время визита.")
	case errors.Is(err, errVisit):
		httpapi.WriteFieldErrors(w, map[string]string{"visit_at": "Выберите время в будущем."})
	case errors.As(err, &pgErr) && pgErr.ConstraintName == "one_open_application":
		httpapi.WriteError(w, http.StatusConflict, "duplicate_request", "У вас уже есть открытая заявка на это животное.")
	default:
		h.logger.Error("adoption request failed", "error", err)
		httpapi.WriteError(w, http.StatusInternalServerError, "internal_error", "Не удалось выполнить запрос. Попробуйте позже.")
	}
}
