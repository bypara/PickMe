-- +goose Up
ALTER TABLE users ADD COLUMN role text NOT NULL DEFAULT 'visitor'
    CHECK (role IN ('visitor', 'volunteer'));

-- Сохраняем доступ тем, кто уже работал с животными или сменами.
UPDATE users SET role = 'volunteer' WHERE id IN (
    SELECT created_by FROM animals
    UNION SELECT created_by FROM animal_medical_records
    UNION SELECT created_by FROM care_tasks
    UNION SELECT user_id FROM care_completions
    UNION SELECT user_id FROM volunteer_shifts
);

CREATE TABLE user_role_history (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role text NOT NULL CHECK (role IN ('visitor', 'volunteer')),
    changed_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX user_role_history_user_idx ON user_role_history (user_id, id);

INSERT INTO user_role_history (user_id, role) SELECT id, role FROM users;

-- +goose StatementBegin
CREATE FUNCTION record_user_role() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'INSERT' OR OLD.role IS DISTINCT FROM NEW.role THEN
        INSERT INTO user_role_history (user_id, role) VALUES (NEW.id, NEW.role);
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER user_role_changed AFTER INSERT OR UPDATE OF role ON users
    FOR EACH ROW EXECUTE FUNCTION record_user_role();

-- +goose Down
DROP TRIGGER user_role_changed ON users;
DROP FUNCTION record_user_role();
DROP TABLE user_role_history;
ALTER TABLE users DROP COLUMN role;
