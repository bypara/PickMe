-- +goose Up
CREATE TABLE care_tasks (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    animal_id bigint NOT NULL REFERENCES animals(id) ON DELETE CASCADE,
    title text NOT NULL CHECK (char_length(btrim(title)) BETWEEN 1 AND 120),
    created_by bigint NOT NULL REFERENCES users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    deleted_at timestamptz
);

CREATE INDEX care_tasks_animal_idx ON care_tasks (animal_id, id) WHERE deleted_at IS NULL;

CREATE TABLE care_completions (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    task_id bigint NOT NULL REFERENCES care_tasks(id) ON DELETE CASCADE,
    user_id bigint NOT NULL REFERENCES users(id),
    completed_at timestamptz NOT NULL,
    -- Календарная дата у волонтёра может отличаться от даты в UTC.
    completed_on date NOT NULL,
    UNIQUE (task_id, completed_on)
);

-- +goose Down
DROP TABLE care_completions;
DROP TABLE care_tasks;
