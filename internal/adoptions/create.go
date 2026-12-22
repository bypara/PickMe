package adoptions

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/bypara/PickMe/internal/auth"
	"github.com/bypara/PickMe/internal/httpapi"
	"github.com/jackc/pgx/v5"
)

func visitTime(value string, fields map[string]string) time.Time {
	visit, ok := httpapi.ParseTime(value)
	if !ok || !visit.After(time.Now()) {
		fields["visit_at"] = "Укажите будущее время визита с часовым поясом."
	}
	return visit
}

func (h *handler) create(w http.ResponseWriter, r *http.Request) {
	animalID, ok := httpapi.PathID(r)
	if !ok {
		httpapi.WriteError(w, 404, "animal_not_found", "Животное не найдено.")
		return
	}
	var input struct {
		Motivation string `json:"motivation"`
		AboutMe    string `json:"about_me"`
		VisitAt    string `json:"visit_at"`
	}
	if !httpapi.ReadJSON(w, r, &input) {
		return
	}
	fields := make(map[string]string)
	input.Motivation = httpapi.Answer(fields, "motivation", input.Motivation)
	input.AboutMe = httpapi.Answer(fields, "about_me", input.AboutMe)
	visit := visitTime(input.VisitAt, fields)
	if len(fields) > 0 {
		httpapi.WriteFieldErrors(w, fields)
		return
	}
	ctx := r.Context()
	userID, _ := auth.CurrentUser(r)
	var id int64
	err := WithSchedule(ctx, h.db, func(tx pgx.Tx) error {
		var status string
		if err := tx.QueryRow(ctx, "SELECT status FROM animals WHERE id = $1 FOR UPDATE", animalID).Scan(&status); err != nil {
			return err
		}
		if status != "available" {
			return errUnavailable
		}
		if !visit.After(time.Now()) {
			return errVisit
		}
		return tx.QueryRow(ctx, `
            INSERT INTO adoption_requests (animal_id,applicant_id,motivation,about_me,visit_at)
            VALUES ($1,$2,$3,$4,$5) RETURNING id`, animalID, userID, input.Motivation, input.AboutMe, visit).Scan(&id)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		httpapi.WriteError(w, 404, "animal_not_found", "Животное не найдено.")
		return
	}
	if err != nil {
		h.failure(w, err)
		return
	}
	w.Header().Set("Location", "/api/adoption-requests/"+strconv.FormatInt(id, 10))
	h.detail(w, r, id, http.StatusCreated)
}
