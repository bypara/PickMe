package httpserver

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Интеграционный тест запускается на отдельной БД с применёнными миграциями Goose.
func TestVolunteerAPI(t *testing.T) {
	url := os.Getenv("PICKME_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set PICKME_TEST_DATABASE_URL to run PostgreSQL integration tests")
	}
	ctx := t.Context()
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	api := New(db, slog.Default(), false)

	var users []int64
	t.Cleanup(func() {
		for _, query := range []string{
			"DELETE FROM volunteer_shifts WHERE user_id = ANY($1)",
			"DELETE FROM animals WHERE created_by = ANY($1)",
			"DELETE FROM users WHERE id = ANY($1)",
		} {
			if _, err := db.Exec(context.Background(), query, users); err != nil {
				t.Error(err)
			}
		}
	})
	session := func(name string) string {
		token := make([]byte, 32)
		rand.Read(token)
		digest := sha256.Sum256(token)
		var id int64
		err := db.QueryRow(ctx, `
            INSERT INTO users (full_name, email, password_hash, role) VALUES ($1, $2, 'unused', 'volunteer') RETURNING id`,
			name, rand.Text()+"@example.test").Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		users = append(users, id)
		_, err = db.Exec(ctx, `
            INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, now() + interval '1 hour')`,
			digest[:], id)
		if err != nil {
			t.Fatal(err)
		}
		return base64.RawURLEncoding.EncodeToString(token)
	}
	first, second := session("Первый волонтёр"), session("Второй волонтёр")
	request := func(token, method, path, body, zone string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("X-Time-Zone", zone)
		r.Header.Set("Content-Type", "application/json")
		if token != "" {
			r.AddCookie(&http.Cookie{Name: "pickme_session", Value: token})
		}
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		return w
	}
	const east = "Pacific/Kiritimati"
	check := func(token, method, path, body string, status int) string {
		t.Helper()
		w := request(token, method, path, body, east)
		if w.Code != status {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, w.Code, status, w.Body)
		}
		return w.Body.String()
	}
	readID := func(body string) string {
		t.Helper()
		var item struct{ ID string }
		if err := json.Unmarshal([]byte(body), &item); err != nil || item.ID == "" {
			t.Fatal(body)
		}
		return item.ID
	}

	var animal int64
	err = db.QueryRow(ctx, `
        INSERT INTO animals (name, found_location, breed, created_by)
        VALUES ('Тест', 'Приют', 'Метис', $1) RETURNING id`, users[0]).Scan(&animal)
	if err != nil {
		t.Fatal(err)
	}
	care := fmt.Sprintf("/api/animals/%d/care-tasks", animal)
	check("", "GET", care, "", 401)
	check("", "POST", care, "{}", 401)
	check(first, "GET", "/api/animals/0/care-tasks", "", 404)
	if w := request(first, "GET", care, "", "Unknown/Zone"); w.Code != 400 {
		t.Fatal(w.Code)
	}
	check(first, "POST", care, `{"title":"  "}`, 422)
	check(first, "POST", care, `{"title":"Уход","created_by":"1"}`, 400)
	task := "/api/care-tasks/" + readID(check(first, "POST", care, `{"title":" Покормить "}`, 201))
	completion := task + "/completion"
	check(second, "DELETE", task, "", 404)
	check("", "PUT", completion, "", 401)
	results := make(chan int, 2)
	for _, token := range []string{first, second} {
		go func() { results <- request(token, "PUT", completion, "", east).Code }()
	}
	a, b := <-results, <-results
	if !(a == 204 && b == 409 || a == 409 && b == 204) {
		t.Fatalf("completion race: %d %d", a, b)
	}
	body := check(first, "GET", care, "", 200)
	var list struct {
		Tasks []struct {
			Owner string `json:"completed_by"`
		}
	}
	if err := json.Unmarshal([]byte(body), &list); err != nil || len(list.Tasks) != 1 || !strings.Contains(body, "+14:00") {
		t.Fatal(body)
	}
	owner, other := first, second
	if list.Tasks[0].Owner == strconv.FormatInt(users[1], 10) {
		owner, other = second, first
	}
	check(other, "DELETE", completion, "", 409)
	check(owner, "PUT", completion, "", 204)
	if check(first, "GET", care, "", 200) != body {
		t.Fatal("duplicate completion changed the record")
	}
	// У Гонолулу и Киритимати всегда соседние календарные даты.
	west := request(first, "GET", care, "", "Pacific/Honolulu")
	if west.Code != 200 || !strings.Contains(west.Body.String(), `"completed_at":null`) {
		t.Fatal(west.Body)
	}
	check(owner, "DELETE", completion, "", 204)
	check(other, "PUT", completion, "", 204)
	check(first, "DELETE", task, "", 204)
	check(first, "PUT", completion, "", 404)
	if !strings.Contains(check(first, "GET", care, "", 200), `"tasks":[]`) {
		t.Fatal("deleted task is visible")
	}

	const shifts = "/api/shifts"
	if w := request(first, "GET", shifts, "", ""); w.Code != 400 {
		t.Errorf("missing time zone: %d", w.Code)
	}
	check("", "GET", shifts, "", 401)
	check("", "POST", shifts, "{}", 401)
	check(first, "GET", shifts+"?from=2026-02-30", "", 422)
	check(first, "POST", shifts, `{"user_id":"1"}`, 400)
	check(first, "POST", shifts, `{"planned_start":"2020-01-01T12:00:00Z","planned_end":"2020-01-01T14:00:00Z"}`, 422)
	check(first, "POST", shifts, `{"planned_start":"2099-01-01T10:00:00+24:00","planned_end":"2099-01-01T15:00:00Z"}`, 422)
	start := time.Now().UTC().Add(48 * time.Hour).Truncate(time.Hour)
	booking := func(at time.Time) string {
		return fmt.Sprintf(`{"planned_start":"%s","planned_end":"%s"}`, at.Format(time.RFC3339), at.Add(time.Hour).Format(time.RFC3339))
	}
	for range 2 {
		go func() { results <- request(first, "POST", shifts, booking(start), east).Code }()
	}
	a, b = <-results, <-results
	if !(a == 201 && b == 409 || a == 409 && b == 201) {
		t.Fatalf("booking race: %d %d", a, b)
	}
	id := readID(check(second, "POST", shifts, booking(start), 201))
	path := shifts + "/" + id
	check(first, "POST", shifts, booking(start.Add(time.Hour)), 201)
	loc, err := time.LoadLocation(east)
	if err != nil {
		t.Fatal(err)
	}
	date := start.In(loc).Format(time.DateOnly)
	dayPath := shifts + "?from=" + date + "&to=" + date
	marker := `"id":"` + id + `"`
	dayBody := check(first, "GET", dayPath, "", 200)
	if !strings.Contains(dayBody, marker) || !strings.Contains(dayBody, start.In(loc).Format(time.RFC3339)) {
		t.Fatal("shift missing on the local calendar date")
	}
	if w := request(first, "GET", dayPath, "", "Pacific/Honolulu"); w.Code != 200 || strings.Contains(w.Body.String(), marker) {
		t.Fatal("shift appeared on the wrong local date")
	}
	check(first, "DELETE", path, "", 404)
	check(second, "POST", path+"/check-in", "", 409)
	check(second, "POST", path+"/check-out", "", 409)
	check(second, "DELETE", path, "", 204)
	check(second, "POST", shifts, booking(start), 201)
	if !strings.Contains(check(first, "GET", shifts, "", 200), `"status":"cancelled"`) {
		t.Fatal("missing cancellation")
	}

	// Границы смен сдвигаем в БД, чтобы тест не ждал наступления нужного часа.
	var currentID int64
	err = db.QueryRow(ctx, `
        INSERT INTO volunteer_shifts (user_id, planned_start, planned_end)
        VALUES ($1, now() - interval '1 hour', now() + interval '1 hour') RETURNING id`, users[0]).Scan(&currentID)
	if err != nil {
		t.Fatal(err)
	}
	current := fmt.Sprintf("%s/%d", shifts, currentID)
	check(second, "POST", current+"/check-in", "", 404)
	_, err = db.Exec(ctx, `
        INSERT INTO volunteer_shifts (user_id, planned_start, planned_end, checked_in_at)
        VALUES ($1, now() - interval '3 hours', now() - interval '2 hours', now() - interval '3 hours'),
               ($1, now() - interval '5 hours', now() - interval '4 hours', NULL)`, users[0])
	if err != nil {
		t.Fatal(err)
	}
	var lateID int64
	err = db.QueryRow(ctx, "SELECT id FROM volunteer_shifts WHERE user_id = $1 AND checked_in_at IS NOT NULL", users[0]).Scan(&lateID)
	if err != nil {
		t.Fatal(err)
	}
	check(first, "POST", current+"/check-in", "", 409)
	check(first, "POST", fmt.Sprintf("%s/%d/check-out", shifts, lateID), "", 204)
	yesterday := time.Now().In(loc).AddDate(0, 0, -1).Format(time.DateOnly)
	history := check(second, "GET", shifts+"?from="+yesterday+"&to="+date, "", 200)
	if !strings.Contains(history, `"status":"missed"`) || !strings.Contains(history, `"status":"completed"`) {
		t.Fatal("missed shift or late checkout missing in schedule")
	}
	check(first, "POST", current+"/check-in", "", 204)
	check(first, "POST", current+"/check-in", "", 204)
	check(first, "DELETE", current, "", 409)
	check(second, "POST", current+"/check-out", "", 404)
	check(first, "POST", current+"/check-out", "", 204)
	check(first, "POST", current+"/check-out", "", 204)
	check(first, "POST", current+"/check-in", "", 409)
	if !strings.Contains(check(second, "GET", shifts, "", 200), `"status":"completed"`) {
		t.Fatal("missing completed shift")
	}
}
