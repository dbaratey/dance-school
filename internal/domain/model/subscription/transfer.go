package subscription

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"takt/internal/domain/model/shared"
)

type BankAccount struct {
	Recipient     string `json:"recipient"`
	INN           string `json:"inn"`
	KPP           string `json:"kpp"`
	Account       string `json:"account"`
	Bank          string `json:"bank"`
	BIC           string `json:"bic"`
	Correspondent string `json:"correspondent"`
}

var kppPattern = regexp.MustCompile("^[0-9]{4}[0-9A-Z]{2}[0-9]{3}$")

func digits(s string, n int) bool {
	if len(s) != n || strings.Trim(s, "0") == "" {
		return false
	}
	for _, ch := range s {
		if ch < '0' || ch > '9' {
			return false
		}
	}
	return true
}
func accountValid(prefix, account string) bool {
	if !digits(account, 20) {
		return false
	}
	sum := 0
	for i, d := range prefix + account {
		sum += int(d-'0') * [3]int{7, 1, 3}[i%3]
	}
	return sum%10 == 0
}
func validINN(s string) bool {
	check := func(weights ...int) bool {
		total := 0
		for i, w := range weights {
			total += int(s[i]-'0') * w
		}
		return total%11%10 == int(s[len(weights)]-'0')
	}
	return digits(s, 10) && check(2, 4, 10, 3, 5, 9, 4, 6, 8) ||
		digits(s, 12) && check(7, 2, 4, 10, 3, 5, 9, 4, 6, 8) && check(3, 7, 2, 4, 10, 3, 5, 9, 4, 6, 8)
}
func qrName(s string, limit int) bool {
	return s != "" && utf8.RuneCountInString(s) <= limit && !strings.ContainsAny(s, "|=�") &&
		strings.IndexFunc(s, func(r rune) bool { return !unicode.IsPrint(r) }) < 0
}
func (a *BankAccount) Validate() error {
	a.Recipient = strings.TrimSpace(a.Recipient)
	a.Bank = strings.TrimSpace(a.Bank)
	if !qrName(a.Recipient, 160) || !qrName(a.Bank, 45) {
		return shared.Fault("Проверьте получателя и банк. Уберите переносы строк и символы | и =")
	}
	if !validINN(a.INN) {
		return shared.Fault("Проверьте ИНН получателя")
	}
	if a.KPP != "" && (!kppPattern.MatchString(a.KPP) || strings.HasPrefix(a.KPP, "00")) {
		return shared.Fault("Проверьте КПП получателя")
	}
	if !digits(a.BIC, 9) {
		return shared.Fault("БИК должен содержать 9 цифр")
	}
	if !accountValid(a.BIC[6:], a.Account) {
		return shared.Fault("Проверьте расчётный счёт и БИК банка")
	}
	if !accountValid("0"+a.BIC[4:6], a.Correspondent) {
		return shared.Fault("Проверьте корреспондентский счёт и БИК банка")
	}
	return nil
}

// The QR describes a bank instruction, never evidence of receipt.
type Transfer struct {
	BankAccount
	Purpose string `json:"purpose"`
	Payload string `json:"payload"`
}

func (a BankAccount) Transfer(purpose string, due int64) *Transfer {
	if due <= 0 || a.Validate() != nil || !qrName(purpose, 210) {
		return nil
	}
	fields := []string{"ST00012", "Name=" + a.Recipient, "PersonalAcc=" + a.Account, "BankName=" + a.Bank, "BIC=" + a.BIC, "CorrespAcc=" + a.Correspondent, "PayeeINN=" + a.INN}
	if a.KPP != "" {
		fields = append(fields, "KPP="+a.KPP)
	}
	fields = append(fields, fmt.Sprintf("Sum=%d", due), "Purpose="+purpose)
	return &Transfer{BankAccount: a, Purpose: purpose, Payload: strings.Join(fields, "|")}
}
