package subscription

// Defaults are copied once, at studio registration. All amounts are in kopecks.
type Defaults struct {
	Version        int64 `json:"version"`
	Mode           Mode  `json:"mode"`
	MonthlyBase    int64 `json:"monthlyBase"`
	MonthlyPerRoom int64 `json:"monthlyPerRoom"`
	DailyBase      int64 `json:"dailyBase"`
	DailyPerRoom   int64 `json:"dailyPerRoom"`
	PerBooking     int64 `json:"perBooking"`
	Gift           int64 `json:"gift"`
}

func (d Defaults) Valid() bool {
	if d.Version < 1 || (d.Mode != Monthly && d.Mode != Daily) {
		return false
	}
	for _, v := range []int64{d.MonthlyBase, d.MonthlyPerRoom, d.DailyBase, d.DailyPerRoom, d.PerBooking, d.Gift} {
		if v < 0 || v > MaxRate {
			return false
		}
	}
	return true
}
