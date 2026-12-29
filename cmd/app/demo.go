package main

import (
	"context"
	"fmt"
	"takt/internal/adapters/output/postgres"
	"takt/internal/application/commands"
	"takt/internal/domain/model/studio"
	"time"
)

func seed(ctx context.Context, s *postgres.Store, opts postgres.Options) error {
	const owner = "+70000000000"
	bs, e := s.Owned(ctx, owner)
	if e != nil || len(bs) > 0 {
		return e
	}
	now := time.Now().UTC().Add(3 * time.Hour)
	h := commands.New(s, s, func() time.Time { return now.AddDate(0, 0, -5) })
	biz, e := h.CreateBusiness(ctx, owner, "Forma Studio")
	if e != nil {
		return e
	}
	if _, e = h.SaveHook(ctx, owner, postgres.DefaultHook(biz, opts.Trusted, opts.Token)); e != nil {
		return e
	}
	var ids []string
	for i, name := range []string{"Лофт", "Океан", "Олива", "Персик", "Пион", "Луна"} {
		rate := []int{1500, 1200, 1000, 1300, 1100, 900}[i]
		room := studio.Settings{Name: name, Rate: rate, Area: []int{85, 65, 48, 72, 55, 40}[i], Color: i,
			Rules: []studio.Rule{{Mask: 31, Start: 1080, End: 1380, Min: 30, Rate: rate + 300}, {Mask: 96, Start: 480, End: 1380, Min: 30, Rate: rate + 200}}}
		for j := 0; j < 7; j++ {
			room.Week = append(room.Week, studio.Hours{Start: 480, End: 1380})
		}
		id, e := h.SaveRoom(ctx, owner, biz, "", room)
		if e != nil {
			return e
		}
		ids = append(ids, id)
	}
	names := []string{"Анна Соколова", "Илья Волков", "Мария Орлова", "Ольга Морозова", "Денис Ким", "София Белова", "Полина Смирнова", "Дарья Лебедева", "Артём Попов", "Елена Козлова", "Лиза Крылова", "Вера Фомина", "Максим Павлов", "Алёна Ларина", "Алина Новикова", "Иван Денисов", "Инна Миронова", "Алиса Романова", "Марк Жуков", "Олеся Васина", "Инга Котова", "Рита Петрова", "Пётр Титов", "Яна Фёдорова"}
	for d := -1; d <= 4; d++ {
		day := now.AddDate(0, 0, d).Format("2006-01-02")
		for i, v := range [][3]int{{0, 18, 21}, {1, 16, 19}, {2, 20, 24}, {3, 17, 20}, {4, 22, 25}, {5, 18, 22}, {0, 23, 27}, {1, 21, 24}, {3, 23, 26}, {2, 26, 29}, {5, 25, 28}, {4, 16, 18}, {1, 27, 31}, {3, 29, 32}, {0, 30, 33}, {4, 30, 34}, {2, 33, 36}, {5, 34, 38}, {1, 36, 39}, {0, 38, 42}, {4, 37, 40}, {3, 39, 42}, {2, 40, 44}, {5, 41, 44}} {
			if d != 0 && (i+d)%4 == 0 {
				continue
			}
			j := (i + len(names) + 3*d) % len(names)
			id, e := h.Reserve(ctx, owner, commands.ReserveCommand{Business: biz, Room: ids[(v[0]+6+d)%6], Name: names[j], Phone: fmt.Sprintf("+7000000%04d", j+1), Date: day, Start: v[1] * 30, End: v[2] * 30, Admin: true})
			if e != nil {
				return e
			}
			if j%3 != 1 {
				if e = h.Change(ctx, owner, commands.ChangeCommand{Business: biz, ID: id, Status: "paid", Version: 1}, nil); e != nil {
					return e
				}
			}
		}
	}
	return nil
}
