package ports

import (
	"context"
	"takt/internal/domain/model/booking"
	"takt/internal/domain/model/hook"
	"takt/internal/domain/model/shared"
	"takt/internal/domain/model/studio"
	"time"
)

type Identity interface {
	Session(context.Context, string) (shared.Phone, error)
	Login(context.Context, string, shared.Phone) error
	Logout(context.Context, string) error
}
type Listing struct {
	Booking       booking.State
	Company, Hall string
}
type Attempt struct {
	Number, Code         int
	At                   time.Time
	URL, Response, Error string
	Manual               bool
}
type Delivery struct {
	HookID, HookName                 string
	Target                           hook.Config
	Failed, Manual, Enabled, Blocked bool
	Next                             time.Time
	ID                               int64
	Business, Kind                   string
	Data                             []byte
	Attempts                         int
	LastError                        string
	Delivered                        bool
	Created                          time.Time
}
type Reader interface {
	Subscribe(business string) (<-chan struct{}, func())
	Business(context.Context, string) (studio.Business, error)
	Owned(context.Context, shared.Phone) ([]studio.Business, error)
	Rooms(context.Context, string) ([]studio.Room, error)
	Room(context.Context, string, string) (studio.Room, error)
	Calendar(context.Context, string, string, int) ([]Listing, error)
	Mine(context.Context, shared.Phone) ([]Listing, error)
	Log(context.Context, string, LogFilter) ([]Delivery, error)
	Attempts(context.Context, string, int64) ([]Attempt, error)
	Hooks(context.Context, string) ([]hook.Config, error)
	TrustedURL() string
}
type LogFilter struct {
	Before int64
	HookID string
	Failed bool
}
type Writer interface {
	CanReserve(context.Context, string) error
	SaveProfile(context.Context, string, studio.Profile, int) error
	TrustedURL() string
	LockHook(context.Context, string, string) (hook.Config, error)
	SaveHook(context.Context, hook.Subscription) error
	TestHook(context.Context, hook.Config) (int64, error)
	Retry(context.Context, string, int64, int) error
	Business(context.Context, string) (studio.Business, error)
	Room(context.Context, string, string) (studio.Room, error)
	SaveRoom(context.Context, studio.Room, bool) error
	LockBooking(context.Context, string, string) (booking.Booking, error)
	Save(context.Context, booking.Event) error
	Accept(context.Context, string, string, string) (bool, error)
}
type UnitOfWork interface {
	CreateBusiness(context.Context, studio.Business) error
	Within(context.Context, func(Writer) error) error
}
type Outbox interface {
	Dispatch(context.Context, Publisher) (bool, error)
}
type Publisher interface {
	Publish(context.Context, Delivery) Attempt
}
