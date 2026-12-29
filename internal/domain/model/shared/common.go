package shared

import (
	"strings"
	"time"
	"unicode/utf8"
)

type Fault string

func (f Fault) Error() string { return string(f) }

const (
	Suspended           Fault = "Приём новых бронирований временно приостановлен"
	SubscriptionChanged Fault = "Данные подписки изменились. Обновите страницу"
	Unauthorized        Fault = "Войдите по номеру телефона"
	Denied              Fault = "Недостаточно прав"
	Missing             Fault = "Запись не найдена"
	Overlap             Fault = "Это время уже занято. Выберите другой интервал"
	Invalid             Fault = "Проверьте заполненные поля"
	Closed              Fault = "Зал закрыт в выбранное время"
	Past                Fault = "Выберите время в будущем"
	ProfileChanged      Fault = "Настройки изменились в другой вкладке. Загрузите актуальные данные"
	Stale               Fault = "Данные изменились. Откройте бронь заново"
	Cancelled           Fault = "Бронь уже отменена"
)

func Name(s string) (string, error) {
	s = strings.Join(strings.Fields(s), " ")
	if s == "" || utf8.RuneCountInString(s) > 80 {
		return "", Fault("Введите название или имя до 80 символов")
	}
	return s, nil
}

type Phone string

func NewPhone(raw string) (Phone, error) {
	s := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(raw)
	s = strings.TrimPrefix(s, "+")
	if len(s) == 10 {
		s = "7" + s
	}
	if len(s) == 11 && s[0] == '8' {
		s = "7" + s[1:]
	}
	if len(s) != 11 || s[0] != '7' || strings.Trim(s, "0123456789") != "" {
		return "", Fault("Введите номер в формате +7 999 123-45-67")
	}
	return Phone("+" + s), nil
}

type Slot struct {
	day        time.Time
	start, end int
}

func NewSlot(date string, start, end int) (Slot, error) {
	d, e := time.Parse("2006-01-02", date)
	if e != nil || d.Year() < 1 || start < 0 || end > 1440 || start >= end || start%30 != 0 || end%30 != 0 {
		return Slot{}, Invalid
	}
	return Slot{d, start, end}, nil
}
func (s Slot) Date() string { return s.day.Format("2006-01-02") }
func (s Slot) Weekday() int { return (int(s.day.Weekday()) + 6) % 7 }
func (s Slot) Start() int   { return s.start }
func (s Slot) End() int     { return s.end }
func (s Slot) Future(now time.Time) error {
	if !s.day.Add(time.Duration(s.start) * time.Minute).After(now.UTC().Add(3 * time.Hour)) {
		return Past
	}
	return nil
}
