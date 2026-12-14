package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
	// В минимальном образе приложения нет системной базы часовых поясов.
	_ "time/tzdata"
)

// UserLocation проверяет переданное браузером имя часового пояса IANA.
func UserLocation(w http.ResponseWriter, r *http.Request) (*time.Location, bool) {
	name := r.Header.Get("X-Time-Zone")
	if name != "" && name != "Local" && len(name) <= 128 {
		loc, err := time.LoadLocation(name)
		if err == nil {
			return loc, true
		}
	}
	WriteError(w, http.StatusBadRequest, "invalid_time_zone", "Передайте часовой пояс пользователя в X-Time-Zone, например Europe/Moscow.")
	return nil, false
}

// PathID принимает положительный идентификатор без знака и ведущих нулей.
func PathID(r *http.Request) (int64, bool) {
	value := r.PathValue("id")
	id, err := strconv.ParseInt(value, 10, 64)
	return id, err == nil && id > 0 && value == strconv.FormatInt(id, 10)
}

// Answer проверяет обязательное текстовое поле анкеты.
func Answer(fields map[string]string, name, value string) string {
	value = strings.TrimSpace(value)
	if value == "" || utf8.RuneCountInString(value) > 1000 || strings.ContainsRune(value, 0) {
		fields[name] = "Введите ответ длиной от 1 до 1000 символов."
	}
	return value
}

// ReadJSON читает один объект до 16 КиБ и отклоняет неизвестные поля.
func ReadJSON(w http.ResponseWriter, r *http.Request, input any) bool {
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
		WriteError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "Размер запроса превышает 16 КиБ.")
	} else {
		WriteError(w, http.StatusBadRequest, "invalid_body", "Отправьте один JSON-объект с известными полями.")
	}
	return false
}
