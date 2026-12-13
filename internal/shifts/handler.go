// Package shifts ведёт общее расписание и личные отметки волонтёров.
package shifts

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/bypara/PickMe/internal/auth"
	"github.com/bypara/PickMe/internal/httpapi"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type handler struct {
	db     *pgxpool.Pool
	logger *slog.Logger
}

// RegisterRoutes закрывает расписание и все операции со сменами действующей сессией.
func RegisterRoutes(mux *http.ServeMux, accounts *auth.Handler, db *pgxpool.Pool, logger *slog.Logger) {
	h := handler{db: db, logger: logger}
	mux.Handle("GET /api/shifts", accounts.Protected(h.list))
	mux.Handle("POST /api/shifts", accounts.Protected(h.create))
	mux.Handle("DELETE /api/shifts/{id}", accounts.Protected(h.cancel))
	mux.Handle("POST /api/shifts/{id}/check-in", accounts.Protected(h.checkIn))
	mux.Handle("POST /api/shifts/{id}/check-out", accounts.Protected(h.checkOut))
}

func (h *handler) databaseError(w http.ResponseWriter, err error) {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.ConstraintName {
		case "volunteer_shifts_no_overlap":
			httpapi.WriteError(w, http.StatusConflict, "shift_overlap", "На это время у вас уже есть смена.")
			return
		case "volunteer_shifts_one_active":
			httpapi.WriteError(w, http.StatusConflict, "active_shift", "Сначала завершите предыдущую смену.")
			return
		}
	}
	h.logger.Error("shift request failed", "error", err)
	httpapi.WriteError(w, http.StatusInternalServerError, "internal_error", "Не удалось выполнить запрос. Попробуйте позже.")
}
