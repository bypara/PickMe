package httpserver

import (
	"context"
	"crypto/rand"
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

	"github.com/bypara/PickMe/internal/adoptions"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Запросы проходят через реальную регистрацию, cookie и проверку ролей.
func TestAdoptions(t *testing.T) {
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
		for _, sql := range []string{
			"DELETE FROM adoption_requests WHERE applicant_id = ANY($1)",
			"DELETE FROM animals WHERE created_by = ANY($1)",
			"DELETE FROM volunteer_shifts WHERE user_id = ANY($1)",
			"DELETE FROM users WHERE id = ANY($1)",
		} {
			if _, err := db.Exec(context.Background(), sql, users); err != nil {
				t.Error(err)
			}
		}
	})
	send := func(cookie *http.Cookie, method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/api/"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Time-Zone", "Asia/Kathmandu")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		api.ServeHTTP(w, req)
		return w
	}
	check := func(cookie *http.Cookie, method, path, body string, status int) string {
		t.Helper()
		w := send(cookie, method, path, body)
		if w.Code != status {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, w.Code, status, w.Body)
		}
		return w.Body.String()
	}
	require := func(body string, parts ...string) {
		t.Helper()
		for _, part := range parts {
			if !strings.Contains(body, part) {
				t.Fatalf("missing %q in %s", part, body)
			}
		}
	}
	readID := func(body string) string {
		t.Helper()
		var item struct{ ID string }
		if err := json.Unmarshal([]byte(body), &item); err != nil || item.ID == "" {
			t.Fatal(body)
		}
		return item.ID
	}
	register := func(name string) *http.Cookie {
		t.Helper()
		credentials := fmt.Sprintf(`{"email":"%s@example.test","password":"%s","full_name":"%s","role":"volunteer"}`, rand.Text(), rand.Text(), name)
		body := check(nil, "POST", "register", credentials, 201)
		require(body, `"role":"visitor"`)
		id, err := strconv.ParseInt(readID(body), 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		users = append(users, id)
		login := send(nil, "POST", "login", credentials)
		if login.Code != 200 {
			t.Fatal(login.Body)
		}
		require(login.Body.String(), `"role":"visitor"`)
		return login.Result().Cookies()[0]
	}
	first, second := register("Первый волонтёр"), register("Второй волонтёр")
	visitor, other := register("Посетитель один"), register("Посетитель два")
	check(nil, "GET", "me/profile", "", 401)
	for _, path := range []string{"shifts", "animals/1/care-tasks", "animals/1/medical-book", "volunteer/adoption-requests"} {
		check(visitor, "GET", path, "", 403)
	}
	check(visitor, "POST", "animals", "", 403)
	const apply = "me/volunteer-application"
	const form = `{"motivation":"Помогать","experience":"Нет","about_me":"Есть собака"}`
	check(first, "POST", apply, "{}", 422)
	for _, user := range []*http.Cookie{first, second} {
		check(user, "POST", apply, form, 201)
		check(user, "POST", apply, form, 409)
		require(check(user, "GET", "me", "", 200), `"role":"volunteer"`)
		require(check(user, "GET", "me/profile", "", 200), "Помогать", "visitor", "volunteer", "approved_at")
	}

	var animalID int64
	err = db.QueryRow(ctx, `
        INSERT INTO animals(name,breed,found_location,created_by) VALUES ('Бруно','Метис','Парк',$1) RETURNING id`, users[0]).Scan(&animalID)
	if err != nil {
		t.Fatal(err)
	}
	animal := fmt.Sprintf("animals/%d", animalID)
	create := animal + "/adoption-requests"
	check(nil, "POST", create, "{}", 401)
	if _, err := db.Exec(ctx, "INSERT INTO animal_photos (animal_id,content_type,data) VALUES ($1,'image/png',$2)", animalID, []byte{1, 2, 3}); err != nil {
		t.Fatal(err)
	}
	check(nil, "GET", animal+"/photo", "", 200)
	check(visitor, "POST", create, "{}", 422)
	start := time.Now().UTC().Truncate(time.Hour).Add(72 * time.Hour)
	visit := start.Add(time.Hour)
	application := func(at time.Time) string {
		return fmt.Sprintf(`{"motivation":"Дружим","about_me":"Живу за городом","visit_at":"%s"}`, at.Format(time.RFC3339))
	}
	shift := fmt.Sprintf(`{"planned_start":"%s","planned_end":"%s"}`, start.Format(time.RFC3339), start.Add(2*time.Hour).Format(time.RFC3339))
	const inbox = "volunteer/adoption-requests"
	const my = "me/adoption-requests"
	const prefix = "adoption-requests/"
	check(visitor, "POST", create, application(start.Add(-100*time.Hour)), 422)
	near := check(visitor, "POST", create, application(time.Now().Add(20*time.Minute)), 201)
	require(near, `"needs_reschedule":true`)
	check(visitor, "POST", prefix+readID(near)+"/cancel", "", 204)
	pending := check(visitor, "POST", create, application(visit), 201)
	require(pending, `"status":"pending"`, "Дружим")
	one := prefix + readID(pending)
	check(visitor, "POST", create, application(visit), 409)
	check(other, "GET", one, "", 404)
	check(other, "POST", one+"/cancel", "", 404)
	check(first, "GET", one, "", 404)
	queue := check(first, "GET", inbox+"?view=queue", "", 200)
	require(queue, "Бруно")
	if strings.Contains(queue, "Дружим") || strings.Contains(queue, "email") {
		t.Fatal("queue exposes the application")
	}
	check(first, "POST", one+"/claim", "", 409)
	firstShift := readID(check(first, "POST", "shifts", shift, 201))
	require(check(first, "GET", inbox, "", 200), "Бруно", "assigned")
	self := check(first, "POST", create, application(visit), 201)
	require(self, `"status":"pending"`)
	check(first, "POST", prefix+readID(self)+"/claim", "", 409)
	check(first, "POST", prefix+readID(self)+"/cancel", "", 204)
	require(check(first, "GET", one, "", 200), "Живу за городом", "Посетитель один")
	check(second, "GET", one, "", 404)
	check(second, "POST", one+"/approve", "", 404)
	check(visitor, "POST", one+"/approve", "", 403)
	check(first, "POST", one+"/ready", "", 409)
	secondShift := readID(check(second, "POST", "shifts", shift, 201))
	body := check(other, "POST", create, application(visit), 201)
	two := prefix + readID(body)
	require(body, "Второй волонтёр")
	check(first, "POST", one+"/approve", "", 204)
	require(check(nil, "GET", animal, "", 200), `"status":"reserved"`)
	check(second, "POST", two+"/approve", "", 409)
	check(first, "POST", one+"/adopted", "", 409)
	check(first, "POST", one+"/ready", "", 204)
	check(first, "DELETE", "shifts/"+firstShift, "", 204)
	check(first, "GET", one, "", 404)
	require(check(visitor, "GET", my, "", 200), "Второй волонтёр", "ready")
	check(second, "DELETE", "shifts/"+secondShift, "", 204)
	require(check(visitor, "GET", my, "", 200), "pending")
	require(check(nil, "GET", animal, "", 200), `"status":"available"`)

	firstShift = readID(check(first, "POST", "shifts", shift, 201))
	check(first, "POST", one+"/approve", "", 204)
	check(first, "POST", one+"/ready", "", 204)
	check(first, "POST", one+"/not-adopted", "", 204)
	require(check(nil, "GET", animal, "", 200), `"status":"available"`)
	check(first, "POST", two+"/reject", `{"reason":"Нет согласия семьи"}`, 204)
	require(check(other, "GET", two, "", 200), "Нет согласия семьи")
	reschedule := prefix + readID(check(visitor, "POST", create, application(visit), 201))
	check(first, "POST", reschedule+"/approve", "", 204)
	// Конец смены исключён из её интервала.
	newTime := fmt.Sprintf(`{"visit_at":"%s"}`, start.Add(2*time.Hour).Format(time.RFC3339))
	check(visitor, "POST", reschedule+"/reschedule", newTime, 204)
	require(check(visitor, "GET", my, "", 200), "pending")
	check(visitor, "POST", reschedule+"/cancel", "", 204)
	check(visitor, "POST", reschedule+"/cancel", "", 204)
	require(check(nil, "GET", animal, "", 200), `"status":"available"`)

	one = prefix + readID(check(visitor, "POST", create, application(visit), 201))
	two = prefix + readID(check(other, "POST", create, application(visit), 201))
	// Имитируем наступление смены без прихода волонтёра.
	if _, err = db.Exec(ctx, "UPDATE volunteer_shifts SET planned_start=now()-interval '1 minute' WHERE id=$1::text::bigint", firstShift); err != nil {
		t.Fatal(err)
	}
	if err := adoptions.WithSchedule(ctx, db, nil); err != nil {
		t.Fatal(err)
	}
	require(check(visitor, "GET", my, "", 200), "pending")
	check(first, "POST", "shifts/"+firstShift+"/check-in", "", 204)
	require(check(first, "GET", inbox, "", 200), "assigned")
	check(first, "POST", "shifts/"+firstShift+"/check-out", "", 204)
	require(check(visitor, "GET", my, "", 200), "pending")
	check(second, "POST", "shifts", shift, 201)
	require(check(second, "GET", inbox, "", 200), "assigned")
	approvals := make(chan int, 2)
	for _, path := range []string{one, two} {
		go func() { approvals <- send(second, "POST", path+"/approve", "").Code }()
	}
	a, b := <-approvals, <-approvals
	if !(a == 204 && b == 409 || a == 409 && b == 204) {
		t.Fatalf("concurrent approvals: %d %d", a, b)
	}
	winner := one
	adopter := users[2]
	if !strings.Contains(check(visitor, "GET", my, "", 200), `"status":"approved"`) {
		winner = two
		adopter = users[3]
	}
	check(second, "POST", winner+"/ready", "", 204)
	check(second, "POST", winner+"/adopted", "", 204)
	var recorded bool
	if err := db.QueryRow(ctx, "SELECT adopted_by=$2 AND adopted_at IS NOT NULL FROM animals WHERE id=$1", animalID, adopter).Scan(&recorded); err != nil || !recorded {
		t.Fatalf("incorrect adoption record: %v", err)
	}
	check(nil, "GET", animal, "", 404)
	check(nil, "GET", animal+"/photo", "", 404)
	if strings.Contains(check(nil, "GET", "animals", "", 200), `"id":"`+strconv.FormatInt(animalID, 10)+`"`) {
		t.Fatal("adopted animal in public catalog")
	}
	require(check(second, "GET", inbox+"?view=completed", "", 200), "adopted", "Животное уже нашло дом")
	require(check(second, "GET", "me/profile", "", 200), `"adopted_animals":1`)
	check(other, "POST", create, application(visit), 409)
}
