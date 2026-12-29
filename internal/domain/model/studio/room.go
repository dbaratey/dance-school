package studio

import (
	"slices"
	"takt/internal/domain/model/shared"
)

type Hours struct{ Start, End int }
type Rule struct{ Mask, Start, End, Min, Rate int }
type Settings struct {
	Name              string
	Area, Color, Rate int
	Week              []Hours
	Rules             []Rule
}
type Room struct {
	id, business string
	config       Settings
}

func validRange(start, end int) bool {
	return start >= 0 && end <= 1440 && start < end && start%30 == 0 && end%30 == 0
}
func NewRoom(id, business string, s Settings) (Room, error) {
	name, e := shared.Name(s.Name)
	if e != nil {
		return Room{}, e
	}
	s.Name = name
	if id == "" || business == "" || s.Area < 1 || s.Area > 100000 || s.Color < 0 || s.Color > 7 || s.Rate < 1 || s.Rate > 1000000 || len(s.Week) != 7 || len(s.Rules) > 100 {
		return Room{}, shared.Invalid
	}
	for _, h := range s.Week {
		if h != (Hours{}) && !validRange(h.Start, h.End) {
			return Room{}, shared.Fault("Проверьте время работы зала")
		}
	}
	for _, r := range s.Rules {
		if !validRange(r.Start, r.End) || r.Mask < 1 || r.Mask > 127 || r.Min < 30 || r.Min > 1440 || r.Min%30 != 0 || r.Rate < 1 || r.Rate > 1000000 {
			return Room{}, shared.Fault("Проверьте дни, время, длительность и цену тарифа")
		}
	}
	return Room{id, business, s.copy()}, nil
}
func (s Settings) copy() Settings {
	s.Week = slices.Clone(s.Week)
	s.Rules = slices.Clone(s.Rules)
	return s
}
func (r Room) Settings() Settings { return r.config.copy() }
func (r Room) ID() string         { return r.id }
func (r Room) BusinessID() string { return r.business }

// Each half hour uses the most specific qualifying duration. Last rule wins ties.
func (r Room) Price(s shared.Slot) (int64, error) {
	h := r.config.Week[s.Weekday()]
	if s.Start() < h.Start || s.End() > h.End {
		return 0, shared.Closed
	}
	var total int64
	for t := s.Start(); t < s.End(); t += 30 {
		rate, min := r.config.Rate, 0
		for _, p := range r.config.Rules {
			if p.Mask&(1<<s.Weekday()) != 0 && t >= p.Start && t < p.End && s.End()-s.Start() >= p.Min && p.Min >= min {
				rate, min = p.Rate, p.Min
			}
		}
		total += int64(rate) * 50 // kopecks
	}
	return total, nil
}
