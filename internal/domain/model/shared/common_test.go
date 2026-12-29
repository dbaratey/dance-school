package shared

import (
	"testing"
	"time"
)

func TestValues(t *testing.T) {
	if n, e := Name("  Анна  Р. "); n != "Анна Р." || e != nil {
		t.Fatal(n, e)
	}
	if _, e := Name(" "); e == nil {
		t.Fatal("empty name")
	}
	if Invalid.Error() == "" {
		t.Fatal("missing error")
	}
	for _, p := range []string{"9000000000", "8(900)000-00-00", "+7 900 000 00 00"} {
		if v, e := NewPhone(p); v != "+79000000000" || e != nil {
			t.Fatal(v, e)
		}
	}
	if _, e := NewPhone("bad"); e == nil {
		t.Fatal("invalid phone")
	}
	if _, e := NewSlot("bad", 0, 30); e != Invalid {
		t.Fatal(e)
	}
	s, e := NewSlot("2030-01-07", 810, 900)
	if e != nil || s.Start() != 810 || s.End() != 900 || s.Date() != "2030-01-07" || s.Weekday() != 0 {
		t.Fatal(s, e)
	}
	now := time.Date(2030, 1, 7, 10, 30, 0, 0, time.UTC)
	if s.Future(now) != Past || s.Future(now.Add(-time.Second)) != nil {
		t.Fatal("MSK boundary")
	}
}
