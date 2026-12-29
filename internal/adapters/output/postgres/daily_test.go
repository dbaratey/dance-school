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
)

func TestDailyHistory(t *testing.T) {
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
	store, err := postgres.New(ctx, db, postgres.Options{Key: make([]byte, 32)})
	check(err)
	cmds := commands.New(store, store, time.Now)
	const owner = "+79000000018"
	biz, err := cmds.CreateBusiness(ctx, owner, "Февраль")
	check(err)
	exec := func(sql string, args ...any) { t.Helper(); _, err := db.ExecContext(ctx, sql, args...); check(err) }
	exec("UPDATE businesses SET created='2024-02-19 21:00:00+00' WHERE id=$1", biz)
	for _, stamp := range []string{"2024-02-20 10:00:00+03", "2024-02-25 21:00:00+00", "2024-03-01 00:00:00+03"} {
		room, err := cmds.SaveRoom(ctx, owner, biz, "", studio.Settings{Name: "Зал", Area: 40, Rate: 1000, Week: make([]studio.Hours, 7)})
		check(err)
		exec("UPDATE rooms SET created=$2 WHERE id=$1", room, stamp)
	}
	exec("INSERT INTO subscription_connection_days VALUES ($1,'2024-02-22',true),($1,'2024-02-25',false),($1,'2024-02-29',true),($1,'2024-03-03',false)", biz)
	exec("UPDATE subscription_rates SET effective='2024-02-01',base=5000,per_room=1000,per_booking=50,mode='daily',daily_base=100,daily_per_room=20 WHERE business=$1", biz)
	for _, tc := range []struct {
		month                    string
		active, paused, roomDays int64
	}{{"2024-02", 6, 4, 9}, {"2024-03", 29, 2, 87}, {"9998-12", 0, 0, 0}} {
		period, err := subscription.Period(tc.month)
		check(err)
		row, err := store.OwnedSubscription(ctx, period, biz, owner)
		check(err)
		if row.ActiveDays != tc.active || row.PausedDays != tc.paused || row.RoomDays != tc.roomDays || row.Total != 100*tc.active+20*tc.roomDays || row.OtherRates.Base != 5000 {
			t.Errorf("%s: %+v, %d", tc.month, row.DayUnits, row.Total)
		}
	}
}
