package animals

import (
    "bytes"
    "encoding/json"
    "errors"
    "io"
    "net/http"
    "regexp"
    "strings"
    "time"
    "unicode/utf8"

    "github.com/bypara/PickMe/internal/auth"
    "github.com/bypara/PickMe/internal/httpapi"
    "github.com/jackc/pgx/v5"
    "github.com/jackc/pgx/v5/pgconn"
)

type medicalProfileInput struct {
    OwnerStatus         string  `json:"owner_status"`
    ShelterName         string  `json:"shelter_name"`
    OwnerName           string  `json:"owner_name"`
    OwnerPhone          string  `json:"owner_phone"`
    Species             string  `json:"species"`
    Sex                 string  `json:"sex"`
    BirthDate           *string `json:"birth_date"`
    Color               string  `json:"color"`
    DistinguishingMarks string  `json:"distinguishing_marks"`
    MicrochipNumber     string  `json:"microchip_number"`
}

type medicalRecordInput struct {
    RecordType  string  `json:"record_type"`
    OccurredOn  string  `json:"occurred_on"`
    Title       string  `json:"title"`
    ProductName string  `json:"product_name"`
    NextDueOn   *string `json:"next_due_on"`
    Notes       string  `json:"notes"`
}

var microchipPattern = regexp.MustCompile(`^[0-9]{15}$`)

func (h *Handler) putMedicalProfile(w http.ResponseWriter, r *http.Request) {
    id, ok := readAnimalID(r)
    if !ok {
        animalNotFound(w)
        return
    }
    var input medicalProfileInput
    if !readMedicalJSON(w, r, &input) {
        return
    }
    if fields := input.validate(); len(fields) > 0 {
        httpapi.WriteFieldErrors(w, fields)
        return
    }

    result, err := h.db.Exec(r.Context(), `
        INSERT INTO animal_medical_profiles (
            animal_id, owner_status, shelter_name, owner_name, owner_phone, species, sex,
            birth_date, color, distinguishing_marks, microchip_number
        )
        SELECT id, $2, $3, $4, $5, $6, $7, $8::text::date, $9, $10, NULLIF($11, '')
        FROM animals WHERE id = $1
        ON CONFLICT (animal_id) DO UPDATE SET
            owner_status = EXCLUDED.owner_status, shelter_name = EXCLUDED.shelter_name,
            owner_name = EXCLUDED.owner_name, owner_phone = EXCLUDED.owner_phone,
            species = EXCLUDED.species, sex = EXCLUDED.sex, birth_date = EXCLUDED.birth_date,
            color = EXCLUDED.color, distinguishing_marks = EXCLUDED.distinguishing_marks,
            microchip_number = EXCLUDED.microchip_number`,
        id, input.OwnerStatus, input.ShelterName, input.OwnerName, input.OwnerPhone,
        input.Species, input.Sex, input.BirthDate, input.Color, input.DistinguishingMarks,
        input.MicrochipNumber,
    )
    var pgErr *pgconn.PgError
    switch {
    case errors.As(err, &pgErr) && pgErr.Code == "23505" &&
        pgErr.ConstraintName == "animal_medical_profiles_microchip_number_key":
        httpapi.WriteError(w, http.StatusConflict, "microchip_in_use", "Этот чип уже указан у другого животного.")
    case err != nil:
        h.internalError(w, "save medical profile", err)
    case result.RowsAffected() == 0:
        animalNotFound(w)
    default:
        w.WriteHeader(http.StatusNoContent)
    }
}

func (h *Handler) createMedicalRecord(w http.ResponseWriter, r *http.Request) {
    id, ok := readAnimalID(r)
    if !ok {
        animalNotFound(w)
        return
    }
    var input medicalRecordInput
    if !readMedicalJSON(w, r, &input) {
        return
    }
    if fields := input.validate(); len(fields) > 0 {
        httpapi.WriteFieldErrors(w, fields)
        return
    }

    userID, _ := auth.CurrentUser(r)
    record, err := scanMedicalRecord(h.db.QueryRow(r.Context(), `
        INSERT INTO animal_medical_records (
            animal_id, record_type, occurred_on, title, product_name, next_due_on, notes, created_by
        )
        SELECT id, $2, $3::text::date, $4, $5, $6::text::date, $7, $8
        FROM animals WHERE id = $1
        RETURNING `+medicalRecordColumns,
        id, input.RecordType, input.OccurredOn, input.Title, input.ProductName,
        input.NextDueOn, input.Notes, userID,
    ))
    switch {
    case errors.Is(err, pgx.ErrNoRows):
        animalNotFound(w)
    case err != nil:
        h.internalError(w, "create medical record", err)
    default:
        httpapi.WriteJSON(w, http.StatusCreated, record)
    }
}

func readMedicalJSON(w http.ResponseWriter, r *http.Request, input any) bool {
    body := http.MaxBytesReader(w, r.Body, 16*1024)
    decoder := json.NewDecoder(body)
    var payload json.RawMessage
    err := decoder.Decode(&payload)
    if err == nil {
        var extra json.RawMessage
        err = decoder.Decode(&extra)
        if errors.Is(err, io.EOF) && payload[0] == '{' {
            object := json.NewDecoder(bytes.NewReader(payload))
            object.DisallowUnknownFields()
            if object.Decode(input) == nil {
                return true
            }
        }
    }
    var limit *http.MaxBytesError
    if errors.As(err, &limit) {
        httpapi.WriteError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "Размер запроса превышает 16 КиБ.")
    } else {
        httpapi.WriteError(w, http.StatusBadRequest, "invalid_body", "Отправьте один JSON-объект с известными полями.")
    }
    return false
}

func (p *medicalProfileInput) validate() map[string]string {
    fields := make(map[string]string)
    if p.OwnerStatus == "" {
        p.OwnerStatus = "unknown"
    }
    if p.Sex == "" {
        p.Sex = "unknown"
    }
    switch p.OwnerStatus {
    case "unknown", "shelter", "private":
    default:
        fields["owner_status"] = "Допустимые значения: unknown, shelter, private."
    }
    switch p.Sex {
    case "unknown", "female", "male":
    default:
        fields["sex"] = "Допустимые значения: unknown, female, male."
    }

    validateMedicalText(fields, "species", &p.Species, 60, true)
    validateMedicalText(fields, "shelter_name", &p.ShelterName, 120, false)
    validateMedicalText(fields, "owner_name", &p.OwnerName, 120, false)
    validateMedicalText(fields, "owner_phone", &p.OwnerPhone, 40, false)
    validateMedicalText(fields, "color", &p.Color, 100, false)
    validateMedicalText(fields, "distinguishing_marks", &p.DistinguishingMarks, 500, false)

    if p.OwnerStatus != "shelter" && p.ShelterName != "" {
        fields["shelter_name"] = "Укажите статус shelter для названия приюта."
    }
    if p.OwnerStatus != "private" && p.OwnerName != "" {
        fields["owner_name"] = "Укажите статус private для имени владельца."
    }
    if p.OwnerStatus != "private" && p.OwnerPhone != "" {
        fields["owner_phone"] = "Укажите статус private для телефона владельца."
    }
    p.MicrochipNumber = strings.TrimSpace(p.MicrochipNumber)
    if p.MicrochipNumber != "" && !microchipPattern.MatchString(p.MicrochipNumber) {
        fields["microchip_number"] = "Номер чипа должен содержать 15 цифр."
    }
    if p.BirthDate != nil {
        validatePastDate(fields, "birth_date", *p.BirthDate)
    }
    return fields
}

func (r *medicalRecordInput) validate() map[string]string {
    fields := make(map[string]string)
    switch r.RecordType {
    case "vaccination", "parasite_treatment", "note":
    default:
        fields["record_type"] = "Выберите vaccination, parasite_treatment или note."
    }

    validateMedicalText(fields, "title", &r.Title, 120, true)
    validateMedicalText(fields, "product_name", &r.ProductName, 120, false)
    validateMedicalText(fields, "notes", &r.Notes, 2000, false)
    validatePastDate(fields, "occurred_on", r.OccurredOn)
    if r.RecordType == "note" && r.ProductName != "" {
        fields["product_name"] = "Название препарата указывается для процедур."
    }
    if r.NextDueOn != nil {
        switch {
        case r.RecordType == "note":
            fields["next_due_on"] = "Дата повторения указывается для процедур."
        case !validMedicalDate(*r.NextDueOn):
            fields["next_due_on"] = "Укажите дату в формате YYYY-MM-DD."
        case fields["occurred_on"] == "" && *r.NextDueOn < r.OccurredOn:
            fields["next_due_on"] = "Дата повторения не может быть раньше даты процедуры."
        }
    }
    return fields
}

func validateMedicalText(fields map[string]string, key string, value *string, maxLength int, required bool) {
    *value = strings.TrimSpace(*value)
    switch {
    case required && *value == "":
        fields[key] = "Заполните поле."
    case utf8.RuneCountInString(*value) > maxLength || strings.ContainsRune(*value, 0):
        fields[key] = "Сократите текст или удалите недопустимые символы."
    }
}

func validMedicalDate(value string) bool {
    date, err := time.Parse(time.DateOnly, value)
    return err == nil && date.Year() >= 1 && date.Format(time.DateOnly) == value
}

func validatePastDate(fields map[string]string, key, value string) {
    switch {
    case !validMedicalDate(value):
        fields[key] = "Укажите дату в формате YYYY-MM-DD."
    case value > time.Now().UTC().Format(time.DateOnly):
        fields[key] = "Дата не может быть в будущем."
    }
}