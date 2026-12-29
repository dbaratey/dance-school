package postgres

import "testing"

func TestCalendarFeed(t *testing.T) {
	var feed calendarFeed
	first, stop := feed.Subscribe("a")
	second, stopSecond := feed.Subscribe("a")
	defer stopSecond()
	other, stopOther := feed.Subscribe("b")
	defer stopOther()
	check := func(ch <-chan struct{}, want bool) {
		t.Helper()
		select {
		case <-ch:
			if !want {
				t.Fatal("unexpected notification")
			}
		default:
			if want {
				t.Fatal("missing notification")
			}
		}
	}
	feed.broadcast("a")
	feed.broadcast("a")
	check(first, true)
	check(first, false)
	check(second, true)
	check(other, false)
	stop()
	feed.broadcast("")
	check(first, false)
	check(second, true)
	check(other, true)
}
