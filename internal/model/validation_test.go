package model

import (
	"testing"
	"time"
)

func TestValidContact(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"13812345678", true},
		{"19912345678", true},
		{"12812345678", false}, // 2 not allowed as second digit
		{"1381234567", false},  // too short
		{"foo@example.com", true},
		{"foo@", false},
		{"", false},
	}
	for _, c := range cases {
		if got := ValidContact(c.in); got != c.want {
			t.Errorf("ValidContact(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestNotFutureTime(t *testing.T) {
	if !NotFutureTime(time.Now().Add(-time.Hour)) {
		t.Error("past time should be valid")
	}
	if NotFutureTime(time.Now().Add(time.Hour)) {
		t.Error("future time should be invalid")
	}
}

func TestValidEnums(t *testing.T) {
	if !ValidCategory("证件") {
		t.Error("证件 should be valid category")
	}
	if ValidCategory("不存在") {
		t.Error("unknown category should be invalid")
	}
	if !ValidItemType(TypeFound) || !ValidItemType(TypeLost) {
		t.Error("FOUND/LOST should be valid types")
	}
	if ValidItemType("OTHER") {
		t.Error("unknown type should be invalid")
	}
	if !ValidItemStatus(StatusOpen) {
		t.Error("known status should be valid")
	}
	if ValidItemStatus("UNKNOWN") {
		t.Error("unknown status should be invalid")
	}
}

func TestCanTransition(t *testing.T) {
	legal := []struct{ from, to ItemStatus }{
		{StatusOpen, StatusClaimPending},
		{StatusOpen, StatusClosed},
		{StatusClaimPending, StatusClaimed},
		{StatusClaimPending, StatusOpen},
		{StatusClaimPending, StatusClosed},
		{StatusClosed, StatusOpen},
	}
	for _, c := range legal {
		if !CanTransition(c.from, c.to) {
			t.Errorf("transition %s -> %s should be legal", c.from, c.to)
		}
	}

	illegal := []struct{ from, to ItemStatus }{
		{StatusOpen, StatusClaimed},
		{StatusClaimed, StatusOpen},
		{StatusClaimed, StatusClosed},
		{StatusClosed, StatusClaimPending},
		{StatusOpen, StatusOpen},
	}
	for _, c := range illegal {
		if CanTransition(c.from, c.to) {
			t.Errorf("transition %s -> %s should be illegal", c.from, c.to)
		}
	}
}
