package service

import (
	"testing"

	"lostfound/internal/repository"
)

func TestStatsRangeKeepsBothBounds(t *testing.T) {
	got := statsRange(StatsInput{
		TimeFrom: "2026-08-01T00:00:00Z",
		TimeTo:   "2026-08-02T00:00:00Z",
	})
	want := repository.StatsTimeRange{
		From: "2026-08-01T00:00:00Z",
		To:   "2026-08-02T00:00:00Z",
	}
	if got != want {
		t.Fatalf("statsRange() = %+v, want %+v", got, want)
	}
}
