package subscription

import "testing"

func TestMonthlyBill(t *testing.T) {
	u := Units{Rooms: 2, Bookings: 3, Cancelled: 7, Minutes: 60, Clients: 1}
	rates := Rates{Base: 10000, PerRoom: 101, PerBooking: 75}
	if got := rates.Bill(u, 4000); got != (Balance{Total: 10427, Paid: 4000, Due: 6427}) {
		t.Fatal(got)
	}
	if got := (Rates{}).Bill(u, 100); got.Credit != 100 || got.Due != 0 {
		t.Fatal(got)
	}
	if !(Rates{}).Valid() || (Rates{PerBooking: -1}).Valid() || (Rates{Base: MaxRate + 1}).Valid() {
		t.Fatal("rates")
	}
	if _, err := Period("2026-13"); err == nil {
		t.Fatal("month")
	}
}

func TestDailyBill(t *testing.T) {
	units := Units{DayUnits: DayUnits{ActiveDays: 4, PausedDays: 2, RoomDays: 7}, Rooms: 2, Bookings: 3, Cancelled: 1}
	rates := Rates{Mode: Daily, Base: 10000, PerRoom: 101, PerBooking: 75}
	if got := rates.Bill(units, 4000); got != (Balance{Total: 40932, Paid: 4000, Due: 36932}) {
		t.Fatal(got)
	}
	if got := rates.Bill(Units{Bookings: 3}, 500); got.Total != 225 || got.Credit != 275 {
		t.Fatal(got)
	}
	if (Rates{Mode: "weekly"}).Valid() || !rates.Valid() {
		t.Fatal("mode")
	}
}

func TestWelcomeGift(t *testing.T) {
	r := Rates{PerBooking: 2000}
	for _, tc := range []struct{ n, left, due int64 }{{0, 10000, 0}, {1, 8000, 0}, {5, 0, 0}, {6, 0, 2000}} {
		b := r.BillWithGift(Units{Bookings: tc.n}, 0, 10000, 10000)
		if b.Due != tc.due || b.GiftLeft != tc.left || b.Paid != 0 || b.Credit != 0 || b.GiftUsed != 10000-tc.left {
			t.Fatal(b)
		}
	}
	r.Base = 3000
	b := r.BillWithGift(Units{Bookings: 1}, 3500, 10000, 750)
	if b.GiftUsed != 750 || b.Due != 750 || b.GiftLeft != 0 {
		t.Fatal(b)
	}
}
