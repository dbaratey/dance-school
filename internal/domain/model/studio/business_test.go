package studio

import (
	"strings"
	"testing"
)

func TestBusinessProfile(t *testing.T) {
	p, err := NewProfile("  Танцы  и  спорт ", " Москва,  ул. Садовая, 1 ", "8 (999) 123-45-67")
	if err != nil || p.Name != "Танцы и спорт" || p.Address != "Москва, ул. Садовая, 1" || p.ContactPhone != "+79991234567" {
		t.Fatal(p, err)
	}
	if p, err = NewProfile("Студия", " ", ""); err != nil || p.ContactPhone != "" || p.Address != "" {
		t.Fatal(p, err)
	}
	for _, bad := range [][3]string{{" ", "", ""}, {"Студия", strings.Repeat("я", 301), ""}, {"Студия", "", "555"}, {"Студия", "\x00", ""}} {
		if _, err := NewProfile(bad[0], bad[1], bad[2]); err == nil {
			t.Fatal("invalid profile accepted")
		}
	}
}
