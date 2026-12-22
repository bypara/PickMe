package adoptions

import (
	"context"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/bypara/PickMe/internal/auth"
	"github.com/bypara/PickMe/internal/httpapi"
	"github.com/jackc/pgx/v5"
)

func (h *handler) change(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := httpapi.PathID(r)
		if !ok {
			h.failure(w, pgx.ErrNoRows)
			return
		}
		userID, _ := auth.CurrentUser(r)
		ctx := r.Context()
		var visit time.Time
		var reason string
		if action == "reschedule" {
			var input struct {
				Visit string `json:"visit_at"`
			}
			if !httpapi.ReadJSON(w, r, &input) {
				return
			}
			fields := make(map[string]string)
			visit = visitTime(input.Visit, fields)
			if len(fields) > 0 {
				httpapi.WriteFieldErrors(w, fields)
				return
			}
		}
		if action == "reject" && r.ContentLength != 0 {
			var input struct {
				Reason string `json:"reason"`
			}
			if !httpapi.ReadJSON(w, r, &input) {
				return
			}
			reason = strings.TrimSpace(input.Reason)
			if utf8.RuneCountInString(reason) > 1000 || strings.ContainsRune(reason, 0) {
				httpapi.WriteFieldErrors(w, map[string]string{"reason": "Укажите причину длиной до 1000 символов."})
				return
			}
		}

		err := WithSchedule(ctx, h.db, func(tx pgx.Tx) error {
			var item waitingRequest
			var owner int64
			var absent bool
			err := tx.QueryRow(ctx, `
                SELECT r.id,r.animal_id,r.applicant_id,r.visit_at,r.status,
                       coalesce(s.user_id,0),coalesce(`+lostShift+`,false)
                FROM adoption_requests r LEFT JOIN volunteer_shifts s ON s.id = r.shift_id
                WHERE r.id=$1 FOR UPDATE OF r`, id).Scan(&item.ID, &item.AnimalID, &item.ApplicantID,
				&item.VisitAt, &item.Status, &owner, &absent)
			if err != nil {
				return err
			}
			switch action {
			case "cancel", "reschedule":
				if item.ApplicantID != userID {
					return pgx.ErrNoRows
				}
				return item.changeVisit(ctx, tx, visit)
			case "claim":
				if owner == userID && item.Status == "assigned" && !absent {
					return nil
				}
				if item.Status != "pending" || item.ApplicantID == userID {
					return errState
				}
				shift, err := findShift(ctx, tx, item, userID)
				if err != nil {
					return err
				}
				if shift == 0 {
					return errShift
				}
				_, err = tx.Exec(ctx, "UPDATE adoption_requests SET shift_id=$2, status='assigned' WHERE id=$1", id, shift)
				return err
			default:
				if owner != userID || item.ApplicantID == userID {
					return pgx.ErrNoRows
				}
				if absent {
					return errShift
				}
				return item.process(ctx, tx, action, reason)
			}
		})
		if err != nil {
			h.failure(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// При переносе подтверждение и назначение относятся к старому времени визита.
func (item waitingRequest) changeVisit(ctx context.Context, tx pgx.Tx, visit time.Time) error {
	switch item.Status {
	case "pending", "assigned":
	case "approved", "ready":
		if err := item.release(ctx, tx); err != nil {
			return err
		}
	case "cancelled":
		if visit.IsZero() {
			return nil
		}
		return errState
	default:
		return errState
	}
	if visit.IsZero() {
		_, err := tx.Exec(ctx, "UPDATE adoption_requests SET status='cancelled' WHERE id=$1", item.ID)
		return err
	}
	if !visit.After(time.Now()) {
		return errVisit
	}
	if visit.Equal(item.VisitAt) {
		return errState
	}
	_, err := tx.Exec(ctx, `
        UPDATE adoption_requests SET status='pending', visit_at=$2, shift_id=NULL WHERE id=$1`, item.ID, visit)
	return err
}

func (item waitingRequest) release(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, "UPDATE animals SET status='available' WHERE id=$1 AND status='reserved'", item.AnimalID)
	return err
}

// Переходы перечислены явно. Поставить произвольный статус через JSON нельзя.
func (item waitingRequest) process(ctx context.Context, tx pgx.Tx, action, reason string) error {
	var next string
	switch action {
	case "approve":
		if item.Status != "assigned" {
			return errState
		}
		result, err := tx.Exec(ctx, "UPDATE animals SET status='reserved' WHERE id=$1 AND status='available'", item.AnimalID)
		if err != nil {
			return err
		}
		if result.RowsAffected() == 0 {
			return errUnavailable
		}
		next = "approved"
	case "reject":
		if item.Status != "assigned" {
			return errState
		}
		next = "rejected"
	case "ready":
		if item.Status != "approved" {
			return errState
		}
		next = "ready"
	case "not-adopted":
		if item.Status != "ready" {
			return errState
		}
		if err := item.release(ctx, tx); err != nil {
			return err
		}
		next = "not_adopted"
	case "adopted":
		if item.Status != "ready" {
			return errState
		}
		if err := item.transfer(ctx, tx); err != nil {
			return err
		}
		next = "adopted"
	default:
		return errState
	}
	_, err := tx.Exec(ctx, "UPDATE adoption_requests SET status=$2,reason=$3 WHERE id=$1", item.ID, next, reason)
	return err
}

func (item waitingRequest) transfer(ctx context.Context, tx pgx.Tx) error {
	result, err := tx.Exec(ctx, `
        UPDATE animals SET status='adopted', adopted_by=$2, adopted_at=now()
        WHERE id=$1 AND status='reserved'`, item.AnimalID, item.ApplicantID)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return errUnavailable
	}
	// Закрываем оставшиеся заявки в той же транзакции, что и передачу.
	_, err = tx.Exec(ctx, `
        UPDATE adoption_requests SET status='cancelled',reason='Животное уже нашло дом.'
        WHERE animal_id=$1 AND id<>$2 AND status IN ('pending','assigned')`, item.AnimalID, item.ID)
	return err
}
