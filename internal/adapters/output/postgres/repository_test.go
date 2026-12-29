package postgres_test

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"sync/atomic"
	api "takt/internal/adapters/input/http"
	"takt/internal/adapters/output/postgres"
	"takt/internal/adapters/output/webhook"
	"takt/internal/application/commands"
	"takt/internal/application/queries"
	"takt/internal/domain/model/shared"
	"takt/internal/domain/model/studio"
	"testing"
	"time"
)

func TestPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires separate TEST_DATABASE_URL")
	}
	ctx := context.Background()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	db, e := sql.Open("postgres", dsn)
	check(e)
	defer db.Close()
	db.SetMaxOpenConns(16)
	var retried atomic.Int32
	var target atomic.Value
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Idempotency-Key") == target.Load() && retried.Add(1) == 1 {
			w.WriteHeader(503)
			return
		}
		w.WriteHeader(204)
	}))
	defer mock.Close()
	s, e := postgres.New(ctx, db, postgres.Options{Trusted: mock.URL, Token: "demo", Key: make([]byte, 32)})
	check(e)
	cmds := commands.New(s, s, func() time.Time { return time.Time{} })
	q := queries.New(s, s)
	const owner = "+79000000011"
	const customer = "+79000000012"
	biz, e := cmds.CreateBusiness(ctx, owner, "Компания A")
	check(e)
	biz2, e := cmds.CreateBusiness(ctx, "+79000000013", "Компания Б")
	check(e)
	_, e = cmds.SaveHook(ctx, owner, postgres.DefaultHook(biz, mock.URL, "demo"))
	check(e)
	r := studio.Settings{Name: "Лофт", Rate: 1000, Area: 25, Week: make([]studio.Hours, 7)}
	r.Week[0].End = 1440
	room, e := cmds.SaveRoom(ctx, owner, biz, "", r)
	check(e)
	room2, e := cmds.SaveRoom(ctx, "+79000000013", biz2, "", r)
	check(e)
	cmd := commands.ReserveCommand{Business: biz, Room: room, Name: "Аня", Date: "2030-01-07", Start: 600, End: 690}
	var wg sync.WaitGroup
	type result struct {
		id  string
		err error
	}
	attempts := make(chan result, 12)
	for i := 0; i < cap(attempts); i++ {
		wg.Add(1)
		go func() { defer wg.Done(); id, e := cmds.Reserve(ctx, customer, cmd); attempts <- result{id, e} }()
	}
	wg.Wait()
	close(attempts)
	var id string
	losers := 0
	for a := range attempts {
		if a.err == shared.Overlap {
			losers++
		} else {
			check(a.err)
			id = a.id
		}
	}
	if id == "" || losers != 11 {
		t.Fatalf("expected 11 conflicts, got %d", losers)
	}
	public, e := q.Calendar(ctx, customer, biz, cmd.Date, 1, 60)
	check(e)
	if public.Rooms[0].Prices[600] != 100000 || len(public.Bookings) != 1 || public.Bookings[0].Name != "" || public.Bookings[0].ID != "" || public.Bookings[0].Amount != 0 {
		t.Fatal("public data")
	}
	info, e := q.Integration(ctx, owner, biz)
	check(e)
	if len(info.Events) != 1 {
		t.Fatal("outbox not atomic")
	}
	if _, e = q.Integration(ctx, customer, biz); e != shared.Denied {
		t.Fatal("access to secret")
	}
	second := cmd
	second.Start = 690
	second.End = 750
	_, e = cmds.Reserve(ctx, customer, second)
	check(e)
	move := commands.ChangeCommand{Business: biz, ID: id, Version: 1, Date: cmd.Date, Room: room, Start: 660, End: 720}
	if e = cmds.Change(ctx, owner, move, nil); e != shared.Overlap {
		t.Fatal("move overlap", e)
	}
	move.End = 690
	move.Room = room2
	if e = cmds.Change(ctx, owner, move, nil); e != shared.Missing {
		t.Fatal("cross-tenant move", e)
	}
	other := cmd
	other.Business = biz2
	other.Room = room2
	_, e = cmds.Reserve(ctx, customer, other)
	check(e)
	mine, e := q.Mine(ctx, customer)
	check(e)
	if len(mine) < 3 {
		t.Fatal("missing history")
	}
	server := api.New(cmds, q, nil, ".", false)
	send := func(key, event, status string, want int) {
		data := fmt.Sprintf(`{"eventId":%q,"bookingId":%q,"status":%q}`, event, id, status)
		req := httptest.NewRequest("POST", "/api/webhooks/"+biz, bytes.NewBufferString(data))
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Content-Type", "application/json")
		out := httptest.NewRecorder()
		server.ServeHTTP(out, req)
		if out.Code != want {
			t.Fatalf("%d: %s", out.Code, out.Body.String())
		}
	}
	send("wrong", "1", "paid", 403)
	send(info.Key, "1", "bad", 400)
	send(info.Key, "1", "paid", 200)
	send(info.Key, "1", "paid", 200)
	send(info.Key, "1", "cancelled", 409)
	send(info.Key, "2", "cancelled", 200)
	send(info.Key, "1", "paid", 200)
	info, e = q.Integration(ctx, owner, biz)
	check(e)
	if len(info.Events) != 4 || info.Events[0].Kind != "booking.cancelled" {
		t.Fatal("duplicates")
	}
	_, e = cmds.Reserve(ctx, customer, cmd)
	check(e)
	// Simulate transient failure and verify the same delivery ID on retry.
	target.Store(fmt.Sprintf("%s-%d", biz, info.Events[3].ID))
	p := webhook.New(mock.URL)
	drain := func() {
		for {
			ok, e := s.Dispatch(ctx, p)
			check(e)
			if !ok {
				break
			}
		}
	}
	drain()
	info, e = q.Integration(ctx, owner, biz)
	check(e)
	if info.Events[4].Error != "HTTP 503" || info.Events[1].Sent {
		t.Fatal("retry or per-booking order")
	}
	time.Sleep(2100 * time.Millisecond)
	drain()
	info, e = q.Integration(ctx, owner, biz)
	check(e)
	if retried.Load() != 2 || !info.Events[0].Sent || info.Events[4].Attempts != 2 {
		t.Fatal("retry failed")
	}
}
