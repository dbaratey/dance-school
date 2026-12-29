package commands

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"takt/internal/domain/model/booking"
	"takt/internal/domain/model/shared"
	"takt/internal/domain/model/studio"
	"takt/internal/domain/ports"
	"time"
)

type Handler struct {
	work ports.UnitOfWork
	auth ports.Identity
	now  func() time.Time
}

func New(work ports.UnitOfWork, auth ports.Identity, now func() time.Time) *Handler {
	return &Handler{work, auth, now}
}

func (h *Handler) Login(ctx context.Context, raw, code, token string) error {
	p, e := shared.NewPhone(raw)
	if e != nil {
		return e
	}
	if code != "0000" {
		return shared.Fault("Неверный код подтверждения")
	}
	return h.auth.Login(ctx, token, p)
}
func (h *Handler) Logout(ctx context.Context, token string) error { return h.auth.Logout(ctx, token) }
func (h *Handler) CreateBusiness(ctx context.Context, user shared.Phone, name string) (string, error) {
	if user == "" {
		return "", shared.Unauthorized
	}
	n, e := shared.Name(name)
	if e != nil {
		return "", e
	}
	id := rand.Text()
	return id, h.work.CreateBusiness(ctx, studio.Business{ID: id, Name: n, Owner: string(user), Secret: rand.Text() + rand.Text()})
}
func (h *Handler) UpdateProfile(ctx context.Context, user shared.Phone, biz, name, address, phone string, version int) error {
	return h.manage(ctx, user, biz, func(tx ports.Writer) error {
		if version < 1 {
			return shared.Invalid
		}
		profile, err := studio.NewProfile(name, address, phone)
		if err != nil {
			return err
		}
		return tx.SaveProfile(ctx, biz, profile, version)
	})
}
func (h *Handler) SaveRoom(ctx context.Context, user shared.Phone, biz, id string, s studio.Settings) (string, error) {
	create := id == ""
	if create {
		id = rand.Text()
	}
	r, e := studio.NewRoom(id, biz, s)
	if e != nil {
		return "", e
	}
	return id, h.work.Within(ctx, func(tx ports.Writer) error {
		b, e := tx.Business(ctx, biz)
		if e != nil {
			return e
		}
		if b.Owner != string(user) {
			return shared.Denied
		}
		return tx.SaveRoom(ctx, r, create)
	})
}

type ReserveCommand struct {
	ExpectedAmount                    int64
	Business, Room, Name, Phone, Date string
	Start, End                        int
	Admin                             bool
}

func (h *Handler) Reserve(ctx context.Context, user shared.Phone, c ReserveCommand) (string, error) {
	if user == "" {
		return "", shared.Unauthorized
	}
	return h.reserve(ctx, user, c)
}

// ReserveGuest takes a contact number only. It never authenticates the
// caller or grants access to the contact's account.
func (h *Handler) ReserveGuest(ctx context.Context, c ReserveCommand) (string, error) {
	if c.Admin || c.ExpectedAmount <= 0 {
		return "", shared.Invalid
	}
	return h.reserve(ctx, "", c)
}

func (h *Handler) reserve(ctx context.Context, user shared.Phone, c ReserveCommand) (string, error) {
	id := rand.Text()
	return id, h.work.Within(ctx, func(tx ports.Writer) error {
		if err := tx.CanReserve(ctx, c.Business); err != nil {
			return err
		}
		p := user
		if c.Admin {
			company, e := tx.Business(ctx, c.Business)
			if e != nil {
				return e
			}
			if company.Owner != string(user) {
				return shared.Denied
			}
		}
		if c.Admin || user == "" {
			var e error
			p, e = shared.NewPhone(c.Phone)
			if e != nil {
				return e
			}
		}
		room, e := tx.Room(ctx, c.Business, c.Room)
		if e != nil {
			return e
		}
		slot, e := shared.NewSlot(c.Date, c.Start, c.End)
		if e != nil {
			return e
		}
		b, e := booking.New(id, c.Name, p, room, slot, h.now())
		if e != nil {
			return e
		}
		if c.ExpectedAmount != 0 && c.ExpectedAmount != b.State().Amount {
			return shared.Fault("Тариф изменился. Откройте форму заново")
		}
		return tx.Save(ctx, b.Event())
	})
}

type ChangeCommand struct {
	ExpectedAmount                   int64
	Business, ID, Status, Room, Date string
	Start, End, Version              int
}
type Webhook struct{ Key, EventID, Fingerprint string }

func (h *Handler) Change(ctx context.Context, user shared.Phone, c ChangeCommand, hook *Webhook) error {
	return h.work.Within(ctx, func(tx ports.Writer) error {
		biz, e := tx.Business(ctx, c.Business)
		if e != nil {
			return e
		}
		admin := biz.Owner == string(user)
		if hook != nil {
			if subtle.ConstantTimeCompare([]byte(hook.Key), []byte(biz.Secret)) != 1 {
				return shared.Denied
			}
			if len(hook.EventID) < 1 || len(hook.EventID) > 150 || c.Status == "" {
				return shared.Invalid
			}
			fresh, e := tx.Accept(ctx, c.Business, hook.EventID, hook.Fingerprint)
			if e != nil || !fresh {
				return e
			}
		} else if user == "" {
			return shared.Unauthorized
		}
		b, e := tx.LockBooking(ctx, c.Business, c.ID)
		if e != nil {
			return e
		}
		s := b.State()
		if !admin && hook == nil {
			if s.Phone != user || c.Status != booking.Canceled {
				return shared.Denied
			}
			if e := s.Time.Future(h.now()); e != nil {
				return e
			}
		}
		if (hook == nil || c.Version != 0) && c.Version != s.Version {
			return shared.Stale
		}
		if c.Status != "" {
			e = b.SetStatus(c.Status)
		} else {
			room, err := tx.Room(ctx, c.Business, c.Room)
			if err != nil {
				return err
			}
			slot, err := shared.NewSlot(c.Date, c.Start, c.End)
			if err != nil {
				return err
			}
			e = b.Move(room, slot, h.now())
		}
		if e != nil || b.Event().Kind == "" {
			return e
		}
		if c.ExpectedAmount != 0 && c.ExpectedAmount != b.State().Amount {
			return shared.Fault("Тариф изменился. Откройте форму заново")
		}
		return tx.Save(ctx, b.Event())
	})
}
