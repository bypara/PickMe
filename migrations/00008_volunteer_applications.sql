-- +goose Up
CREATE TABLE volunteer_applications (
    user_id bigint PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    motivation text NOT NULL CHECK (char_length(btrim(motivation)) BETWEEN 1 AND 1000),
    experience text NOT NULL CHECK (char_length(btrim(experience)) BETWEEN 1 AND 1000),
    about_me text NOT NULL CHECK (char_length(btrim(about_me)) BETWEEN 1 AND 1000),
    approved_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE volunteer_applications;
