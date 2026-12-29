package subscription

import (
	"takt/internal/domain/model/shared"
	"time"
)

const MaxRate int64 = 100_000_000

type Mode string

const (
	Monthly Mode = "monthly"
	Daily   Mode = "daily"
)

type Rates struct {
	Mode       Mode  `json:"mode"`
	Base       int64 `json:"base"`
	PerRoom    int64 `json:"perRoom"`
	PerBooking int64 `json:"perBooking"`
}

func (r Rates) Valid() bool {
	if r.Mode != "" && r.Mode != Monthly && r.Mode != Daily {
		return false
	}
	for _, v := range []int64{r.Base, r.PerRoom, r.PerBooking} {
		if v < 0 || v > MaxRate {
			return false
		}
	}
	return true
}

type DayUnits struct {
	ActiveDays int64 `json:"activeDays"`
	PausedDays int64 `json:"pausedDays"`
	RoomDays   int64 `json:"roomDays"`
}

type Units struct {
	DayUnits
	Rooms     int64 `json:"rooms"`
	Bookings  int64 `json:"bookings"`
	Cancelled int64 `json:"cancelled"`
	Minutes   int64 `json:"minutes"`
	Clients   int64 `json:"clients"`
}
type Balance struct {
	Total    int64 `json:"total"`
	Paid     int64 `json:"paid"`
	Due      int64 `json:"due"`
	Credit   int64 `json:"credit"`
	Gift     int64 `json:"gift"`
	GiftUsed int64 `json:"giftUsed"`
	GiftLeft int64 `json:"giftLeft"`
}

func (r Rates) Bill(u Units, paid int64) Balance {
	return r.BillWithGift(u, paid, 0, 0)
}

// A welcome gift offsets booking fees only. It never counts as a cash payment.
func (r Rates) BillWithGift(u Units, paid, gift, remaining int64) Balance {
	baseUnits, roomUnits := int64(1), u.Rooms
	if r.Mode == Daily {
		baseUnits, roomUnits = u.ActiveDays, u.RoomDays
	}
	fees := r.PerBooking * u.Bookings
	total := r.Base*baseUnits + r.PerRoom*roomUnits + fees
	used := min(fees, remaining)
	net := total - used
	return Balance{Total: total, Paid: paid, Due: max(0, net-paid), Credit: max(0, paid-net),
		Gift: gift, GiftUsed: used, GiftLeft: remaining - used}
}
func Period(month string) (time.Time, error) {
	start, err := time.Parse("2006-01", month)
	if err != nil || start.Year() < 2000 || start.Year() > 9998 {
		return time.Time{}, shared.Invalid
	}
	return start, nil
}
