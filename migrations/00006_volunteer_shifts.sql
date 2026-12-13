-- +goose Up
-- Для сравнения bigint и диапазона времени в одном ограничении GiST.
CREATE EXTENSION IF NOT EXISTS btree_gist;

CREATE TABLE volunteer_shifts (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id bigint NOT NULL REFERENCES users(id),
    planned_start timestamptz NOT NULL,
    planned_end timestamptz NOT NULL,
    checked_in_at timestamptz,
    checked_out_at timestamptz,
    cancelled_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK (planned_end > planned_start),
    CHECK (checked_in_at IS NULL OR (checked_in_at >= planned_start AND checked_in_at < planned_end)),
    CHECK (checked_out_at IS NULL OR (checked_in_at IS NOT NULL AND checked_out_at >= checked_in_at)),
    CHECK (cancelled_at IS NULL OR (checked_in_at IS NULL AND cancelled_at < planned_start)),
    -- Соседние смены разрешены. Отменённая смена освобождает интервал.
    CONSTRAINT volunteer_shifts_no_overlap EXCLUDE USING gist (
        user_id WITH =, tstzrange(planned_start, planned_end, '[)') WITH &&
    ) WHERE (cancelled_at IS NULL)
);

CREATE UNIQUE INDEX volunteer_shifts_one_active ON volunteer_shifts (user_id)
    WHERE checked_in_at IS NOT NULL AND checked_out_at IS NULL;
CREATE INDEX volunteer_shifts_schedule ON volunteer_shifts (planned_start, id);

-- +goose Down
DROP TABLE volunteer_shifts;
-- btree_gist может использоваться другими таблицами этой базы.
