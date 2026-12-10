-- +goose Up
CREATE TABLE animal_medical_profiles (
    animal_id bigint PRIMARY KEY REFERENCES animals(id) ON DELETE CASCADE,
    owner_status text NOT NULL DEFAULT 'unknown'
        CHECK (owner_status IN ('unknown', 'shelter', 'private')),
    shelter_name text NOT NULL DEFAULT '' CHECK (char_length(shelter_name) <= 120),
    owner_name text NOT NULL DEFAULT '' CHECK (char_length(owner_name) <= 120),
    owner_phone text NOT NULL DEFAULT '' CHECK (char_length(owner_phone) <= 40),
    species text NOT NULL CHECK (char_length(btrim(species)) BETWEEN 1 AND 60),
    sex text NOT NULL DEFAULT 'unknown'
        CHECK (sex IN ('unknown', 'female', 'male')),
    birth_date date,
    color text NOT NULL DEFAULT '' CHECK (char_length(color) <= 100),
    distinguishing_marks text NOT NULL DEFAULT ''
        CHECK (char_length(distinguishing_marks) <= 500),
    microchip_number text UNIQUE CHECK (microchip_number ~ '^[0-9]{15}$'),
    CHECK (owner_status = 'shelter' OR shelter_name = ''),
    CHECK (owner_status = 'private' OR (owner_name = '' AND owner_phone = ''))
);

CREATE TABLE animal_medical_records (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    animal_id bigint NOT NULL REFERENCES animals(id) ON DELETE CASCADE,
    record_type text NOT NULL CHECK (record_type IN ('vaccination', 'parasite_treatment', 'note')),
    occurred_on date NOT NULL,
    title text NOT NULL CHECK (char_length(btrim(title)) BETWEEN 1 AND 120),
    product_name text NOT NULL DEFAULT '' CHECK (char_length(product_name) <= 120),
    next_due_on date CHECK (next_due_on >= occurred_on),
    notes text NOT NULL DEFAULT '' CHECK (char_length(notes) <= 2000),
    created_by bigint NOT NULL REFERENCES users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK (record_type <> 'note' OR (product_name = '' AND next_due_on IS NULL))
);

CREATE INDEX animal_medical_records_history_idx
    ON animal_medical_records (animal_id, occurred_on DESC, id DESC);

-- +goose Down
DROP TABLE animal_medical_records;
DROP TABLE animal_medical_profiles;
