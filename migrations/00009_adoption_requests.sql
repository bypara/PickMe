-- +goose Up
ALTER TABLE animals
    ADD COLUMN status text NOT NULL DEFAULT 'available' CHECK (status IN ('available', 'reserved', 'adopted')),
    ADD COLUMN adopted_by bigint REFERENCES users(id),
    ADD COLUMN adopted_at timestamptz,
    ADD CONSTRAINT adoption_details CHECK (
        (status = 'adopted') = (adopted_by IS NOT NULL) AND
        (status = 'adopted') = (adopted_at IS NOT NULL)
    );

CREATE TABLE adoption_requests (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    animal_id bigint NOT NULL REFERENCES animals(id),
    applicant_id bigint NOT NULL REFERENCES users(id),
    motivation text NOT NULL CHECK (char_length(btrim(motivation)) BETWEEN 1 AND 1000),
    about_me text NOT NULL CHECK (char_length(btrim(about_me)) BETWEEN 1 AND 1000),
    visit_at timestamptz NOT NULL,
    -- Ответственного определяет владелец смены.
    shift_id bigint REFERENCES volunteer_shifts(id),
    status text NOT NULL DEFAULT 'pending' CHECK (status IN (
        'pending', 'assigned', 'approved', 'ready', 'adopted', 'not_adopted', 'rejected', 'cancelled'
    )),
    reason text NOT NULL DEFAULT '' CHECK (char_length(reason) <= 1000),
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK (status <> 'pending' OR shift_id IS NULL),
    CHECK (status IN ('pending', 'cancelled', 'rejected') OR shift_id IS NOT NULL)
);

CREATE UNIQUE INDEX one_open_application ON adoption_requests (applicant_id, animal_id)
    WHERE status IN ('pending', 'assigned', 'approved', 'ready');
CREATE UNIQUE INDEX one_reservation ON adoption_requests (animal_id)
    WHERE status IN ('approved', 'ready', 'adopted');
CREATE INDEX adoption_by_shift ON adoption_requests (shift_id, status);
CREATE INDEX adoption_by_applicant ON adoption_requests (applicant_id, visit_at);
CREATE INDEX adoption_queue ON adoption_requests (visit_at, id) WHERE status = 'pending';

CREATE TABLE adoption_request_history (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    request_id bigint NOT NULL REFERENCES adoption_requests(id) ON DELETE CASCADE,
    status text NOT NULL,
    shift_id bigint REFERENCES volunteer_shifts(id),
    visit_at timestamptz NOT NULL,
    reason text NOT NULL,
    changed_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX adoption_history_request ON adoption_request_history (request_id, id);

-- Автоматические переназначения и действия человека попадают в одну историю.
-- +goose StatementBegin
CREATE FUNCTION record_adoption_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'INSERT' OR OLD IS DISTINCT FROM NEW THEN
        INSERT INTO adoption_request_history (request_id, status, shift_id, visit_at, reason)
        VALUES (NEW.id, NEW.status, NEW.shift_id, NEW.visit_at, NEW.reason);
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER adoption_changed AFTER INSERT OR UPDATE ON adoption_requests
    FOR EACH ROW EXECUTE FUNCTION record_adoption_change();

-- +goose Down
DROP TRIGGER adoption_changed ON adoption_requests;
DROP FUNCTION record_adoption_change();
DROP TABLE adoption_request_history;
DROP TABLE adoption_requests;
ALTER TABLE animals DROP CONSTRAINT adoption_details, DROP COLUMN status, DROP COLUMN adopted_by, DROP COLUMN adopted_at;
