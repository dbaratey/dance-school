package booking

import (
	"takt/internal/domain/model/shared"
	"takt/internal/domain/model/studio"
	"time"
)

const (
	Confirmed      = "confirmed"
	Paid           = "paid"
	Canceled       = "cancelled"
	CreatedEvent   = "booking.created"
	UpdatedEvent   = "booking.updated"
	CancelledEvent = "booking.cancelled"
)

type State struct {
	ID, Business, Room, Name, Status string
	Phone                            shared.Phone
	Time                             shared.Slot
	Amount                           int64
	Version                          int
}
type Event struct {
	Kind    string
	Booking State
}
type Booking struct {
	state State
	event string
}

func Restore(s State) (Booking, error) {
	if s.ID == "" || s.Business == "" || s.Room == "" || s.Amount <= 0 || s.Version < 1 || s.Time.End() == 0 || (s.Status != Confirmed && s.Status != Paid && s.Status != Canceled) {
		return Booking{}, shared.Invalid
	}
	name, e := shared.Name(s.Name)
	if e != nil {
		return Booking{}, e
	}
	s.Name = name
	phone, e := shared.NewPhone(string(s.Phone))
	if e != nil {
		return Booking{}, e
	}
	s.Phone = phone
	return Booking{state: s}, nil
}
func New(id, name string, phone shared.Phone, room studio.Room, slot shared.Slot, now time.Time) (Booking, error) {
	if e := slot.Future(now); e != nil {
		return Booking{}, e
	}
	amount, e := room.Price(slot)
	if e != nil {
		return Booking{}, e
	}
	b, e := Restore(State{id, room.BusinessID(), room.ID(), name, Confirmed, phone, slot, amount, 1})
	if e != nil {
		return Booking{}, e
	}
	b.event = CreatedEvent
	return b, nil
}
func (b Booking) State() State        { return b.state }
func (b Booking) Event() Event        { return Event{b.event, b.state} }
func (b *Booking) change(kind string) { b.event = kind; b.state.Version++ }
func (b *Booking) Move(room studio.Room, slot shared.Slot, now time.Time) error {
	if b.state.Status == Canceled {
		return shared.Cancelled
	}
	if room.BusinessID() != b.state.Business {
		return shared.Denied
	}
	if e := slot.Future(now); e != nil {
		return e
	}
	amount, e := room.Price(slot)
	if e != nil {
		return e
	}
	if room.ID() != b.state.Room || slot != b.state.Time {
		b.state.Room, b.state.Time, b.state.Amount = room.ID(), slot, amount
		b.change(UpdatedEvent)
	}
	return nil
}
func (b *Booking) SetStatus(status string) error {
	if status != Confirmed && status != Paid && status != Canceled {
		return shared.Invalid
	}
	if status == b.state.Status {
		return nil
	}
	if b.state.Status == Canceled {
		return shared.Cancelled
	}
	b.state.Status = status
	if status == Canceled {
		b.change(CancelledEvent)
	} else {
		b.change(UpdatedEvent)
	}
	return nil
}
