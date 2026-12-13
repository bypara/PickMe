package shifts

import (
	"testing"
	"time"
)

func TestLocalScheduleDates(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 3, 29, 12, 0, 0, 0, loc)
	for date, hours := range map[string]int{"2026-03-29": 23, "2026-10-25": 25} {
		start, end, ok := dateRange(date, date, now)
		if !ok || start.Hour() != 0 || end.Hour() != 0 || end.Sub(start) != time.Duration(hours)*time.Hour {
			t.Errorf("%s: wrong local boundaries %v to %v", date, start, end)
		}
	}
	start, end, ok := dateRange("", "", now)
	if !ok || start.Day() != 29 || start.Hour() != 0 || end.Day() != 5 || end.Hour() != 0 {
		t.Errorf("wrong default week %v to %v", start, end)
	}
	for _, dates := range [][2]string{{"2026-02-29", "2026-03-01"}, {"", "2026-03-01"}, {"2026-03-02", "2026-03-01"}} {
		if _, _, ok := dateRange(dates[0], dates[1], now); ok {
			t.Errorf("unexpectedly accepted %v", dates)
		}
	}
}
