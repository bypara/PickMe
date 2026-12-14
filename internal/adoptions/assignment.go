// Package adoptions связывает заявки на животных и дежурства волонтёров.
package adoptions

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// WithSchedule сохраняет изменение расписания или заявки и распределение очереди одной транзакцией.
func WithSchedule(ctx context.Context, db *pgxpool.Pool, change func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		// У приюта одна очередь. Берём общий замок до чтения нагрузки, в том числе при нескольких экземплярах API.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(71133, 1)"); err != nil {
			return err
		}
		if change != nil {
			if err := change(tx); err != nil {
				return err
			}
		}
		return distribute(ctx, tx)
	})
}

// Run проверяет наступление смены без явки, даже когда никто не открывает сайт.
func Run(ctx context.Context, db *pgxpool.Pool, logger *slog.Logger) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		if err := WithSchedule(ctx, db, nil); err != nil && ctx.Err() == nil {
			logger.Error("adoption assignment failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

type waitingRequest struct {
	ID          int64
	AnimalID    int64
	ApplicantID int64
	VisitAt     time.Time
	Status      string
}

// После состоявшегося визита волонтёр сохраняет доступ, чтобы зафиксировать результат.
const lostShift = `(s.cancelled_at IS NOT NULL OR s.checked_out_at < r.visit_at
    OR (s.planned_start <= now() AND s.checked_in_at IS NULL))`

func distribute(ctx context.Context, tx pgx.Tx) error {
	rows, err := tx.Query(ctx, `
        SELECT r.id, r.animal_id, r.applicant_id, r.visit_at, r.status
        FROM adoption_requests r LEFT JOIN volunteer_shifts s ON s.id = r.shift_id
        WHERE (r.status = 'pending' AND r.visit_at > now() AND EXISTS (
            SELECT 1 FROM volunteer_shifts slot
            WHERE slot.planned_start <= r.visit_at AND r.visit_at < slot.planned_end
              AND slot.cancelled_at IS NULL AND slot.checked_out_at IS NULL
              AND (slot.planned_start > now() OR slot.checked_in_at IS NOT NULL)
              AND slot.user_id <> r.applicant_id
        ))
           OR (r.status IN ('assigned','approved','ready') AND `+lostShift+`)
        ORDER BY r.visit_at, r.id`)
	if err != nil {
		return err
	}
	queue, err := pgx.CollectRows(rows, pgx.RowToStructByPos[waitingRequest])
	if err != nil {
		return err
	}
	for _, item := range queue {
		shift, err := findShift(ctx, tx, item, 0)
		if err != nil {
			return err
		}
		if shift == 0 && item.Status == "pending" {
			continue
		}
		if shift == 0 && (item.Status == "approved" || item.Status == "ready") {
			if err := item.release(ctx, tx); err != nil {
				return err
			}
		}
		// При прямой замене дежурного сохраняем уже подтверждённую встречу.
		_, err = tx.Exec(ctx, `
            UPDATE adoption_requests SET shift_id = NULLIF($2::bigint,0),
                status = CASE WHEN $2 = 0 THEN 'pending' WHEN status = 'pending' THEN 'assigned' ELSE status END
            WHERE id = $1`, item.ID, shift)
		if err != nil {
			return err
		}
	}
	return nil
}

// Для будущей смены достаточно записи, для начавшейся обязательна отметка прихода.
// При равной нагрузке выбираем смену с меньшим ID, чтобы результат был предсказуем.
func findShift(ctx context.Context, tx pgx.Tx, item waitingRequest, volunteerID int64) (int64, error) {
	var id int64
	err := tx.QueryRow(ctx, `
        SELECT s.id FROM volunteer_shifts s JOIN users u ON u.id = s.user_id
        WHERE u.role = 'volunteer' AND s.user_id <> $1 AND ($3::bigint = 0 OR s.user_id = $3)
          AND s.planned_start <= $2 AND $2 < s.planned_end AND $2 > now()
          AND s.cancelled_at IS NULL AND s.checked_out_at IS NULL
          AND (s.planned_start > now() OR s.checked_in_at IS NOT NULL)
        ORDER BY (
            SELECT count(*) FROM adoption_requests r JOIN volunteer_shifts busy ON busy.id = r.shift_id
            WHERE busy.user_id = s.user_id AND r.status IN ('assigned','approved','ready')
        ), s.id LIMIT 1`, item.ApplicantID, item.VisitAt, volunteerID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return id, err
}
