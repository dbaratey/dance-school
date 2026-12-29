package booking

import (
	"takt/internal/domain/model/shared"
	"takt/internal/domain/model/studio"
	"testing"
	"time"
)

func TestLifecycle(t *testing.T) {
	s := studio.Settings{Name: "A", Rate: 1000, Area: 42, Week: make([]studio.Hours, 7)}
	s.Week[0] = studio.Hours{Start: 480, End: 1320}
	r, _ := studio.NewRoom("r", "b", s)
	other, _ := studio.NewRoom("x", "y", s)
	slot, _ := shared.NewSlot("2030-01-07", 480, 540)
	later, _ := shared.NewSlot(slot.Date(), 600, 720)
	closed, _ := shared.NewSlot(slot.Date(), 0, 30)
	now := time.Time{}
	past := time.Date(2031, 1, 1, 0, 0, 0, 0, time.UTC)
	newBooking := func(s shared.Slot, n time.Time, name string) (Booking, error) {
		return New("id", name, "79000000000", r, s, n)
	}
	if _, e := newBooking(slot, past, "name"); e != shared.Past {
		t.Fatal(e)
	}
	if _, e := newBooking(closed, now, "name"); e != shared.Closed {
		t.Fatal(e)
	}
	if _, e := newBooking(slot, now, ""); e == nil {
		t.Fatal("name")
	}
	if _, e := Restore(State{}); e == nil {
		t.Fatal("state")
	}
	b, e := newBooking(slot, now, "Маша")
	if e != nil || b.Event().Kind != CreatedEvent || b.State().Amount != 100000 {
		t.Fatal(e)
	}
	st := b.State()
	st.Phone = ""
	if _, e = Restore(st); e == nil {
		t.Fatal("phone")
	}
	if b.Move(other, later, now) != shared.Denied || b.Move(r, later, past) != shared.Past || b.Move(r, closed, now) != shared.Closed {
		t.Fatal("bad move")
	}
	if b.Move(r, slot, now) != nil || b.State().Version != 1 {
		t.Fatal("noop")
	}
	if b.Move(r, later, now) != nil || b.State().Amount != 200000 || b.Event().Kind != UpdatedEvent {
		t.Fatal("move")
	}
	if b.SetStatus("invalid") != shared.Invalid || b.SetStatus(Paid) != nil || b.SetStatus(Paid) != nil || b.State().Version != 3 {
		t.Fatal("status")
	}
	if b.SetStatus(Canceled) != nil || b.Event().Kind != CancelledEvent || b.Move(r, slot, now) != shared.Cancelled || b.SetStatus(Paid) != shared.Cancelled {
		t.Fatal("terminal")
	}
}
