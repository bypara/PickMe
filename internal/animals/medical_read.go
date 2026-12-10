package animals

import (
    "context"
    "errors"
    "net/http"

    "github.com/bypara/PickMe/internal/httpapi"
    "github.com/jackc/pgx/v5"
)

type medicalRecord struct {
    ID          int64   `json:"id,string"`
    RecordType  string  `json:"record_type"`
    OccurredOn  string  `json:"occurred_on"`
    Title       string  `json:"title"`
    ProductName string  `json:"product_name,omitempty"`
    NextDueOn   *string `json:"next_due_on,omitempty"`
    Notes       string  `json:"notes,omitempty"`
}

type medicalBook struct {
    Profile *medicalProfileInput `json:"profile"`
    Records []medicalRecord      `json:"records"`
}

const medicalRecordColumns = `id, record_type, to_char(occurred_on, 'YYYY-MM-DD'),
    title, product_name, to_char(next_due_on, 'YYYY-MM-DD'), notes`

func scanMedicalRecord(row pgx.Row) (medicalRecord, error) {
    var record medicalRecord
    err := row.Scan(&record.ID, &record.RecordType, &record.OccurredOn, &record.Title,
        &record.ProductName, &record.NextDueOn, &record.Notes)
    return record, err
}

func (h *Handler) readMedicalBook(ctx context.Context, animalID int64) (medicalBook, error) {
    book := medicalBook{Records: make([]medicalRecord, 0)}
    var profile medicalProfileInput
    err := h.db.QueryRow(ctx, `
        SELECT owner_status, shelter_name, owner_name, owner_phone, species, sex,
            to_char(birth_date, 'YYYY-MM-DD'), color, distinguishing_marks, COALESCE(microchip_number, '')
        FROM animal_medical_profiles WHERE animal_id = $1`, animalID,
    ).Scan(&profile.OwnerStatus, &profile.ShelterName, &profile.OwnerName, &profile.OwnerPhone,
        &profile.Species, &profile.Sex, &profile.BirthDate, &profile.Color,
        &profile.DistinguishingMarks, &profile.MicrochipNumber)
    switch {
    case err == nil:
        book.Profile = &profile
    case !errors.Is(err, pgx.ErrNoRows):
        return medicalBook{}, err
    }

    rows, err := h.db.Query(ctx, `SELECT `+medicalRecordColumns+`
        FROM animal_medical_records WHERE animal_id = $1 ORDER BY occurred_on DESC, id DESC`, animalID)
    if err != nil {
        return medicalBook{}, err
    }
    defer rows.Close()

    for rows.Next() {
        record, err := scanMedicalRecord(rows)
        if err != nil {
            return medicalBook{}, err
        }
        book.Records = append(book.Records, record)
    }
    return book, rows.Err()
}

func (h *Handler) getMedicalBook(w http.ResponseWriter, r *http.Request) {
    id, ok := readAnimalID(r)
    if !ok {
        animalNotFound(w)
        return
    }

    item, err := scanAnimal(h.db.QueryRow(r.Context(), `SELECT `+animalColumns+`
        FROM animals a WHERE a.id = $1`, id))
    if errors.Is(err, pgx.ErrNoRows) {
        animalNotFound(w)
        return
    }
    if err != nil {
        h.internalError(w, "get medical book animal", err)
        return
    }

    book, err := h.readMedicalBook(r.Context(), id)
    if err != nil {
        h.internalError(w, "get medical book", err)
        return
    }
    httpapi.WriteJSON(w, http.StatusOK, struct {
        Animal animal `json:"animal"`
        medicalBook
    }{Animal: item, medicalBook: book})
}