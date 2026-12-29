package subscription

import (
	"strings"
	"testing"
)

func TestBankTransfer(t *testing.T) {
	a := BankAccount{Recipient: "ООО Тест", Bank: "Тестовый банк", BIC: "044525999", INN: "7701234560", Account: "40702810600000000001", Correspondent: "30101810600000000999"}
	if err := a.Validate(); err != nil {
		t.Fatal(err)
	}
	if a.Transfer("Проверка", 0) != nil || a.Transfer("Подмена|Sum=1", 100) != nil {
		t.Fatal("unexpected transfer")
	}
	qr := a.Transfer("Проверка", 123)
	if qr == nil || !strings.Contains(qr.Payload, "|Sum=123|Purpose=Проверка") || strings.Contains(qr.Payload, "|KPP=") {
		t.Fatal(qr)
	}
	for _, bad := range []string{"|Sum=1", "Банк\nТест", "Имя=2", ""} {
		a.Bank = bad
		if a.Validate() == nil {
			t.Fatal(bad)
		}
	}
}
