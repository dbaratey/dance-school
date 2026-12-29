package queries

import (
	"context"
	"encoding/json"
	"sort"
	"strconv"
	"takt/internal/domain/model/shared"
	"takt/internal/domain/model/studio"
	"takt/internal/domain/ports"
	"time"
)

type Handler struct {
	store ports.Reader
	auth  ports.Identity
}

func New(store ports.Reader, auth ports.Identity) *Handler { return &Handler{store, auth} }
func (h *Handler) Session(ctx context.Context, token string) (shared.Phone, error) {
	if token == "" {
		return "", nil
	}
	return h.auth.Session(ctx, token)
}

type Business struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (h *Handler) Owned(ctx context.Context, p shared.Phone) ([]Business, error) {
	list := []Business{}
	if p == "" {
		return list, nil
	}
	bs, e := h.store.Owned(ctx, p)
	if e != nil {
		return nil, e
	}
	for _, b := range bs {
		list = append(list, Business{b.ID, b.Name})
	}
	return list, nil
}

type Hours struct {
	Start int `json:"start"`
	End   int `json:"end"`
}
type Rule struct {
	Hours
	Mask int `json:"mask"`
	Min  int `json:"min"`
	Rate int `json:"rate"`
}
type Room struct {
	ID     string        `json:"id"`
	Name   string        `json:"name"`
	Color  int           `json:"color"`
	Area   int           `json:"area"`
	Rate   int           `json:"rate"`
	Week   []Hours       `json:"week"`
	Rules  []Rule        `json:"rules"`
	Prices map[int]int64 `json:"prices,omitempty"`
}

func (r Room) Settings() studio.Settings {
	s := studio.Settings{Name: r.Name, Color: r.Color, Area: r.Area, Rate: r.Rate}
	for _, a := range r.Week {
		s.Week = append(s.Week, studio.Hours{Start: a.Start, End: a.End})
	}
	for _, a := range r.Rules {
		s.Rules = append(s.Rules, studio.Rule{Start: a.Start, End: a.End, Mask: a.Mask, Min: a.Min, Rate: a.Rate})
	}
	return s
}

type Booking struct {
	Room string `json:"room"`
	Date string `json:"date"`
	Hours
	ID       string `json:"id,omitempty"`
	Business string `json:"business,omitempty"`
	Company  string `json:"company,omitempty"`
	Hall     string `json:"hall,omitempty"`
	Name     string `json:"name,omitempty"`
	Phone    string `json:"phone,omitempty"`
	Amount   int64  `json:"amount,omitempty"`
	Status   string `json:"status,omitempty"`
	Version  int    `json:"version,omitempty"`
}

func present(items []ports.Listing, private bool) []Booking {
	list := []Booking{}
	for _, i := range items {
		s := i.Booking
		b := Booking{Room: s.Room, Date: s.Time.Date(), Hours: Hours{s.Time.Start(), s.Time.End()}}
		if private {
			b.ID, b.Business, b.Company, b.Hall = s.ID, s.Business, i.Company, i.Hall
			b.Name, b.Phone, b.Amount, b.Status, b.Version = s.Name, string(s.Phone), s.Amount, s.Status, s.Version
		}
		list = append(list, b)
	}
	return list
}

// WatchCalendar is public like availability itself. The stream carries no booking data.
func (h *Handler) WatchCalendar(ctx context.Context, business string) (<-chan struct{}, func(), error) {
	if _, err := h.store.Business(ctx, business); err != nil {
		return nil, nil, err
	}
	changes, stop := h.store.Subscribe(business)
	return changes, stop, nil
}

type Calendar struct {
	Suspended      bool         `json:"suspended"`
	Address        string       `json:"address"`
	ContactPhone   shared.Phone `json:"contactPhone"`
	ProfileVersion int          `json:"profileVersion,omitempty"`
	Business
	Admin    bool      `json:"admin"`
	Rooms    []Room    `json:"rooms"`
	Bookings []Booking `json:"bookings"`
}

func (h *Handler) Calendar(ctx context.Context, p shared.Phone, id, date string, days, duration int) (Calendar, error) {
	var result Calendar
	if _, e := time.Parse("2006-01-02", date); e != nil || (days != 1 && days != 7) || duration < 0 || duration > 1440 || duration%30 != 0 || (days != 1 && duration != 0) {
		return result, shared.Invalid
	}
	b, e := h.store.Business(ctx, id)
	if e != nil {
		return result, e
	}
	result.Business = Business{b.ID, b.Name}
	result.Suspended = b.Suspended
	result.Address, result.ContactPhone = b.Address, b.ContactPhone
	result.Admin = b.Owner == string(p)
	if result.Admin {
		result.ProfileVersion = b.ProfileVersion
	}
	rooms, e := h.store.Rooms(ctx, id)
	if e != nil {
		return result, e
	}
	result.Rooms = []Room{}
	for _, r := range rooms {
		s := r.Settings()
		dto := Room{ID: r.ID(), Name: s.Name, Area: s.Area, Rate: s.Rate, Color: s.Color, Rules: []Rule{}}
		for _, a := range s.Week {
			dto.Week = append(dto.Week, Hours{a.Start, a.End})
		}
		for _, a := range s.Rules {
			dto.Rules = append(dto.Rules, Rule{Hours{a.Start, a.End}, a.Mask, a.Min, a.Rate})
		}
		if duration > 0 {
			dto.Prices = make(map[int]int64)
			for start := 0; start+duration <= 1440; start += 30 {
				slot, err := shared.NewSlot(date, start, start+duration)
				if err != nil {
					return result, err
				}
				if amount, err := r.Price(slot); err == nil {
					dto.Prices[start] = amount
				}
			}
		}
		result.Rooms = append(result.Rooms, dto)
	}
	rows, e := h.store.Calendar(ctx, id, date, days)
	result.Bookings = present(rows, result.Admin)
	return result, e
}
func (h *Handler) Mine(ctx context.Context, p shared.Phone) ([]Booking, error) {
	if p == "" {
		return nil, shared.Unauthorized
	}
	rows, e := h.store.Mine(ctx, p)
	return present(rows, true), e
}
func (h *Handler) Quote(ctx context.Context, biz, room, date string, start, end int) (int64, error) {
	s, e := shared.NewSlot(date, start, end)
	if e != nil {
		return 0, e
	}
	r, e := h.store.Room(ctx, biz, room)
	if e != nil {
		return 0, e
	}
	return r.Price(s)
}

type Hook struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	URL     string   `json:"url"`
	Enabled bool     `json:"enabled"`
	Events  []string `json:"events"`
	Headers []string `json:"headers"`
	Retries int      `json:"retries"`
	Delay   int      `json:"delay"`
	Version int      `json:"version"`
}
type Message struct {
	Hook     string          `json:"hook"`
	Name     string          `json:"name"`
	EventID  string          `json:"eventId"`
	Enabled  bool            `json:"enabled"`
	Blocked  bool            `json:"blocked"`
	Failed   bool            `json:"failed"`
	Manual   bool            `json:"manual"`
	Next     time.Time       `json:"next"`
	ID       int64           `json:"id"`
	Kind     string          `json:"kind"`
	Data     json.RawMessage `json:"data"`
	Attempts int             `json:"attempts"`
	Error    string          `json:"error"`
	Sent     bool            `json:"sent"`
	Created  time.Time       `json:"created"`
}
type Integration struct {
	Hooks  []Hook    `json:"hooks"`
	Key    string    `json:"key"`
	Events []Message `json:"events"`
}

func (h *Handler) Integration(ctx context.Context, user shared.Phone, id string) (Integration, error) {
	return h.Journal(ctx, user, id, ports.LogFilter{})
}
func (h *Handler) Journal(ctx context.Context, user shared.Phone, id string, filter ports.LogFilter) (Integration, error) {
	var out Integration
	b, e := h.store.Business(ctx, id)
	if e != nil {
		return out, e
	}
	if b.Owner != string(user) {
		return out, shared.Denied
	}
	hooks, e := h.store.Hooks(ctx, id)
	if e != nil {
		return out, e
	}
	out.Hooks = []Hook{}
	for _, c := range hooks {
		names := []string{}
		for k := range c.Headers {
			names = append(names, k)
		}
		sort.Strings(names)
		out.Hooks = append(out.Hooks, Hook{ID: c.ID, Name: c.Name, URL: c.URL, Enabled: c.Enabled, Headers: names, Retries: c.Retries, Delay: c.Delay, Events: c.Events, Version: c.Version})
	}
	list, e := h.store.Log(ctx, id, filter)
	if e != nil {
		return out, e
	}
	out.Key = b.Secret
	out.Events = []Message{}
	for _, v := range list {
		out.Events = append(out.Events, Message{ID: v.ID, Hook: v.HookID, Name: v.HookName, EventID: v.Business + "-" + strconv.FormatInt(v.ID, 10), Kind: v.Kind, Data: v.Data, Attempts: v.Attempts, Error: v.LastError, Sent: v.Delivered, Created: v.Created, Next: v.Next, Enabled: v.Enabled, Failed: v.Failed, Manual: v.Manual, Blocked: v.Blocked})
	}
	return out, nil
}

type Attempt struct {
	Number   int       `json:"number"`
	Code     int       `json:"code"`
	At       time.Time `json:"at"`
	URL      string    `json:"url"`
	Response string    `json:"response"`
	Error    string    `json:"error"`
	Manual   bool      `json:"manual"`
}

func (h *Handler) Attempts(ctx context.Context, user shared.Phone, biz string, id int64) ([]Attempt, error) {
	b, e := h.store.Business(ctx, biz)
	if e != nil {
		return nil, e
	}
	if b.Owner != string(user) {
		return nil, shared.Denied
	}
	list, e := h.store.Attempts(ctx, biz, id)
	if e != nil {
		return nil, e
	}
	out := []Attempt{}
	for _, v := range list {
		out = append(out, Attempt{v.Number, v.Code, v.At, v.URL, v.Response, v.Error, v.Manual})
	}
	return out, nil
}
