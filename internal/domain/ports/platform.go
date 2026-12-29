package ports

import (
	"context"
	"takt/internal/domain/model/subscription"
	"time"
)

// The bank account belongs to the platform and is selected per subscription.
type StudioSummary struct {
	OtherRates   subscription.Rates        `json:"otherRates"`
	QR           string                    `json:"qr,omitempty"`
	BankAccount  *subscription.BankAccount `json:"bankAccount,omitempty"`
	ID           string                    `json:"id"`
	Name         string                    `json:"name"`
	Address      string                    `json:"address"`
	ContactPhone string                    `json:"contactPhone"`
	Created      time.Time                 `json:"created"`
	Suspended    bool                      `json:"suspended"`
	Version      int64                     `json:"version"`
	Effective    string                    `json:"effective"`
	Rates        subscription.Rates        `json:"rates"`
	subscription.Units
	subscription.Balance
}
type Payment struct {
	ID       string     `json:"id"`
	Amount   int64      `json:"amount"`
	Note     string     `json:"note"`
	Recorded time.Time  `json:"recorded"`
	Voided   *time.Time `json:"voided,omitempty"`
}
type Platform interface {
	Defaults(context.Context) (subscription.Defaults, error)
	SaveDefaults(context.Context, subscription.Defaults) (subscription.Defaults, error)
	StartPlatformSession(context.Context, []byte, time.Time) error
	EndPlatformSession(context.Context, []byte) error
	HasPlatformSession(context.Context, []byte) (bool, error)
	Directory(context.Context, time.Time) ([]StudioSummary, error)
	OwnedSubscription(context.Context, time.Time, string, string) (StudioSummary, error)
	Payments(context.Context, string, time.Time) ([]Payment, error)
	UpdateSubscription(context.Context, string, int64, func(SubscriptionWriter) error) error
}
type SubscriptionWriter interface {
	SetBankAccount(context.Context, *subscription.BankAccount) error
	SetSuspended(context.Context, bool) error
	SetRates(context.Context, time.Time, subscription.Rates) error
	RecordPayment(context.Context, time.Time, Payment) error
	VoidPayment(context.Context, time.Time, string) error
}
