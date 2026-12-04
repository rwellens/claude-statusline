package main

import (
	"testing"
	"time"
)

func costInput(id string, usd float64) Input {
	in := Input{SessionID: id}
	in.Cost.TotalUSD = &usd
	return in
}

func TestLedgerBooksDeltasAndResets(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.Local)
	day := now.Format("2006-01-02")

	steps := []struct {
		cost float64
		want float64 // total booked so far
	}{
		{1.0, 1.0}, // first refresh books everything
		{2.5, 2.5}, // +1.5
		{0.4, 2.9}, // cost went down: session resumed, the whole 0.4 is new
		{0.4, 2.9}, // no change, nothing booked
	}
	for i, s := range steps {
		if err := recordCost(dir, "laptop", costInput("abc", s.cost), now); err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
		l, err := loadLedger(dir)
		if err != nil {
			t.Fatal(err)
		}
		if got := l.days[day]["laptop"]; got != s.want {
			t.Errorf("step %d: booked %v, want %v", i, got, s.want)
		}
	}

	l, _ := loadLedger(dir)
	if l.allTime != 2.9 {
		t.Errorf("all-time total = %v, want 2.9", l.allTime)
	}
}

func TestLedgerRejectsUnsafeSessionID(t *testing.T) {
	err := recordCost(t.TempDir(), "laptop", costInput("../escape", 1), time.Now())
	if err == nil {
		t.Fatal("expected an error for a session id with path characters")
	}
}

func TestLedgerIgnoresInputWithoutCost(t *testing.T) {
	dir := t.TempDir()
	if err := recordCost(dir, "laptop", Input{SessionID: "abc"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	l, err := loadLedger(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(l.machines) != 0 {
		t.Errorf("nothing should be recorded without a cost, got %v", l.machines)
	}
}
