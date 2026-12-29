package postgres_test

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"takt/internal/adapters/output/postgres"
	"takt/internal/application/commands"
	"takt/internal/domain/model/studio"
	"takt/internal/domain/model/subscription"
	"takt/internal/domain/ports"
)

func TestWelcomeAcrossMonths(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires separate TEST_DATABASE_URL")
	}
	ctx := context.Background()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	db, err := sql.Open("postgres", dsn)
	check(err)
	defer db.Close()
	opt := postgres.Options{Key: make([]byte, 32)}
	store, err := postgres.New(ctx, db, opt)
	check(err)
	cmds := commands.New(store, store, time.Now)
	const owner = "+79000000018"
	biz, err := cmds.CreateBusiness(ctx, owner, "Подарок")
	check(err)
	first := time.Now().UTC().Add(3 * time.Hour)
	first = time.Date(first.Year(), first.Month()+1, 1, 0, 0, 0, 0, time.UTC)
	second := first.AddDate(0, 1, 0)
	bill := func(period time.Time) ports.StudioSummary {
		t.Helper()
		row, err := store.OwnedSubscription(ctx, period, biz, owner)
		check(err)
		return row
	}
	initial := bill(first)
	if initial.Rates != (subscription.Rates{Mode: subscription.Monthly, PerBooking: 2000}) || initial.GiftLeft != 10000 || initial.Paid != 0 || initial.Credit != 0 {
		t.Fatal(initial)
	}
	week := make([]studio.Hours, 7)
	for i := range week {
		week[i].End = 1440
	}
	room, err := cmds.SaveRoom(ctx, owner, biz, "", studio.Settings{Name: "Лофт", Rate: 1000, Area: 50, Week: week})
	check(err)
	var ids []string
	for i := 0; i < 6; i++ {
		d := first
		if i >= 3 {
			d = second
		}
		id, err := cmds.Reserve(ctx, owner, commands.ReserveCommand{Business: biz, Room: room, Date: d.Format("2006-01-02"), Name: "Тест", Start: 60 * i, End: 60*i + 60})
		check(err)
		ids = append(ids, id)
		row := bill(d)
		if row.GiftLeft != max(0, 10000-int64(i+1)*2000) || row.Due != max(0, int64(i+1)*2000-10000) || row.Paid != 0 {
			t.Fatal(i, row)
		}
	}
	store, err = postgres.New(ctx, db, opt)
	check(err)
	if a, b := bill(first), bill(second); a.GiftLeft != 4000 || b.GiftUsed != 4000 || b.Due != 2000 {
		t.Fatal(a, b)
	}
	check(cmds.Change(ctx, owner, commands.ChangeCommand{Business: biz, ID: ids[0], Version: 1, Status: "cancelled"}, nil))
	if a, b := bill(first), bill(second); a.GiftLeft != 6000 || b.GiftUsed != 6000 || b.Due != 0 {
		t.Fatal(a, b)
	}
	check(cmds.Change(ctx, owner, commands.ChangeCommand{Business: biz, ID: ids[1], Version: 1, Room: room, Date: second.Format("2006-01-02"), Start: 60, End: 120}, nil))
	if a, b := bill(first), bill(second); a.GiftLeft != 8000 || b.GiftUsed != 8000 || b.Due != 0 {
		t.Fatal(a, b)
	}
	check(store.UpdateSubscription(ctx, biz, 1, func(w ports.SubscriptionWriter) error {
		return w.SetRates(ctx, second, subscription.Rates{PerBooking: 2500})
	}))
	if b := bill(second); b.GiftUsed != 8000 || b.Due != 2000 {
		t.Fatal(b)
	}
}
