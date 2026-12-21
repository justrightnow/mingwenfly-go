package domain

import "testing"

func TestNewMoney(t *testing.T) {
	m, err := NewMoney("1234.56", "CNY")
	if err != nil {
		t.Fatal(err)
	}
	if m.String() != "1234.56" {
		t.Fatalf("got %s", m.String())
	}
}

func TestMoneyAddCurrencyMismatch(t *testing.T) {
	a, _ := NewMoney("10", "CNY")
	b, _ := NewMoney("10", "USD")
	if _, err := a.Add(b); err == nil {
		t.Fatal("expected currency mismatch")
	}
}
