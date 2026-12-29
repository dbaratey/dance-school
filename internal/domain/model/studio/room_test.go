package studio

import (
	"takt/internal/domain/model/shared"
	"testing"
)

func TestTariff(t *testing.T) {
	s := Settings{Name: "А", Area: 40, Rate: 1001, Week: make([]Hours, 7), Rules: []Rule{{1, 1080, 1320, 30, 1500}, {1, 1080, 1200, 120, 1200}, {1, 1080, 1200, 30, 1600}}}
	s.Week[0] = Hours{480, 1380}
	r, e := NewRoom("r", "c", s)
	if e != nil || r.ID() != "r" || r.BusinessID() != "c" {
		t.Fatal(e)
	}
	s.Week[0] = Hours{}
	r.Settings().Rules[0].Mask = 0
	for _, c := range []struct {
		a, b int
		want int64
	}{{1050, 1110, 130050}, {1050, 1170, 230050}, {1200, 1260, 150000}, {480, 510, 50050}} {
		slot, _ := shared.NewSlot("2030-01-07", c.a, c.b)
		if n, e := r.Price(slot); e != nil || n != c.want {
			t.Fatal(c, n, e)
		}
	}
	slot, _ := shared.NewSlot("2030-01-08", 480, 510)
	if _, e := r.Price(slot); e != shared.Closed {
		t.Fatal(e)
	}
	for _, change := range []func(*Settings){
		func(s *Settings) { s.Name = "" }, func(s *Settings) { s.Area = 0 }, func(s *Settings) { s.Week[1] = Hours{5, 21} }, func(s *Settings) { s.Rules[0].Mask = 0 },
	} {
		x := s.copy()
		change(&x)
		if _, e := NewRoom("r", "c", x); e == nil {
			t.Fatal("invalid settings")
		}
	}
}
