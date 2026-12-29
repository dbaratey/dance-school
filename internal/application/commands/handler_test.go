package commands

import (
	"context"
	"takt/internal/domain/model/booking"
	"takt/internal/domain/model/shared"
	"takt/internal/domain/model/studio"
	"takt/internal/domain/ports"
	"testing"
	"time"
)

type mock struct {
	ports.Writer
	ports.UnitOfWork
	ev booking.Event
}

func (m *mock) Within(_ context.Context, f func(ports.Writer) error) error { return f(m) }
func (m *mock) Business(context.Context, string) (studio.Business, error) {
	return studio.Business{Owner: "+79000000001"}, nil
}
func (m *mock) CanReserve(context.Context, string) error { return nil }
func (m *mock) Room(context.Context, string, string) (studio.Room, error) {
	s := studio.Settings{Name: "A", Rate: 500, Area: 30, Week: make([]studio.Hours, 7)}
	s.Week[0].End = 1440
	return studio.NewRoom("r", "c", s)
}
func (m *mock) Save(_ context.Context, e booking.Event) error { m.ev = e; return nil }
func TestReserveIdentity(t *testing.T) {
	m := &mock{}
	h := New(m, nil, func() time.Time { return time.Time{} })
	ctx := context.Background()
	cmd := ReserveCommand{Business: "c", Name: "Олег", Phone: "+79000000001", Date: "2030-01-07", Start: 0, End: 30, Room: "r"}
	const p = "+79000000002"
	if _, e := h.Reserve(ctx, "", cmd); e != shared.Unauthorized {
		t.Fatal(e)
	}
	if _, e := h.Reserve(ctx, p, cmd); e != nil || m.ev.Booking.Phone != p {
		t.Fatal("client impersonation", e)
	}
	cmd.Admin = true
	if _, e := h.Reserve(ctx, p, cmd); e != shared.Denied {
		t.Fatal("privileges", e)
	}
}

func TestRejectEarlierToday(t *testing.T) {
	m := &mock{}
	now := time.Date(2030, 1, 7, 12, 45, 0, 0, time.UTC) // 15:45 Moscow
	h := New(m, nil, func() time.Time { return now })
	ctx := context.Background()
	const owner = "+79000000001"
	const client = "+79000000002"
	cmd := ReserveCommand{Business: "c", Room: "r", Date: "2030-01-07", Start: 840, End: 900,
		Name: "Олег", Phone: client, ExpectedAmount: 50000}
	if _, err := h.ReserveGuest(ctx, cmd); err != shared.Past {
		t.Fatal("guest", err)
	}
	if _, err := h.Reserve(ctx, client, cmd); err != shared.Past {
		t.Fatal("client", err)
	}
	cmd.Admin = true
	if _, err := h.Reserve(ctx, client, cmd); err != shared.Denied {
		t.Fatal("non-owner", err)
	}
	if _, err := h.Reserve(ctx, owner, cmd); err != shared.Past || m.ev.Kind != "" {
		t.Fatal("owner", err)
	}
	now = time.Date(2030, 1, 7, 21, 0, 0, 0, time.UTC)
	if _, err := h.Reserve(ctx, owner, cmd); err != shared.Past {
		t.Fatal("previous Moscow day", err)
	}
}
