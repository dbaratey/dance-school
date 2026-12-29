package studio

import (
	"strings"
	"takt/internal/domain/model/shared"
	"unicode/utf8"
)

type Business struct {
	Suspended               bool
	ID, Name, Owner, Secret string
	Address                 string
	ContactPhone            shared.Phone
	ProfileVersion          int
}

type Profile struct {
	Name, Address string
	ContactPhone  shared.Phone
}

func NewProfile(name, address, phone string) (Profile, error) {
	name, err := shared.Name(name)
	if err != nil {
		return Profile{}, shared.Fault("Укажите название студии длиной от 1 до 80 символов")
	}
	address = strings.Join(strings.Fields(address), " ")
	if utf8.RuneCountInString(address) > 300 || strings.ContainsRune(name+address, 0) {
		return Profile{}, shared.Fault("Проверьте название и адрес. Максимальная длина адреса — 300 символов")
	}
	result := Profile{Name: name, Address: address}
	if phone = strings.TrimSpace(phone); phone != "" {
		result.ContactPhone, err = shared.NewPhone(phone)
		if err != nil {
			return Profile{}, err
		}
	}
	return result, nil
}
