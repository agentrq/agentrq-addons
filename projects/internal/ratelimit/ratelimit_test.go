// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package ratelimit

import (
	"sync"
	"testing"
)

// clock is a budget's clock, moved by hand.
func clock(b *Budget, at *int64) *Budget {
	b.now = func() int64 { return *at }
	return b
}

// A budget is one a second, and each account's own.
func TestBudgetOneASecond(t *testing.T) {
	at := int64(1_000_000)
	b := clock(NewBudget(10), &at)
	if !b.Allow(7) || b.Allow(7) {
		t.Fatal("want one a second")
	}
	if !b.Allow(8) {
		t.Error("each user has their own budget")
	}
	at++
	if !b.Allow(7) {
		t.Error("the next second was refused")
	}
}

// perMinute is the minute's budget, and a minute later it is whole again.
func TestBudgetPerMinuteIsTheSetting(t *testing.T) {
	at := int64(1_000_000)
	b := clock(NewBudget(2), &at)
	for i := 0; i < 2; i++ {
		if !b.Allow(7) {
			t.Fatalf("number %d refused", i+1)
		}
		at++
	}
	if b.Allow(7) {
		t.Error("a third in a minute passed a budget of 2")
	}
	at += 60
	if !b.Allow(7) {
		t.Error("a minute later the budget is spent still")
	}
}

// 0 is no limit: not even one a second.
func TestBudgetNoLimitAtZero(t *testing.T) {
	b := NewBudget(0)
	for i := 0; i < 100; i++ {
		if !b.Allow(7) {
			t.Fatalf("number %d refused with no limit", i+1)
		}
	}
}

// Spent at once by many, a budget lets through no more than it holds.
func TestBudgetIsSafeForConcurrentUse(t *testing.T) {
	b := NewBudget(10)
	var wg sync.WaitGroup
	var mu sync.Mutex
	allowed := 0
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if b.Allow(7) {
				mu.Lock()
				allowed++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if allowed < 1 || allowed > 2 {
		t.Errorf("%d allowed at once, want one a second", allowed)
	}
}

// An account idle for a minute is dropped, at most once a minute; one still
// counting is kept, with its count.
func TestBudgetDropsIdleAccounts(t *testing.T) {
	at := int64(1_000_000)
	b := clock(NewBudget(2), &at)
	b.Allow(7)
	at += 30
	b.Allow(8)
	b.Allow(9)
	if len(b.requests) != 3 {
		t.Fatalf("holds %d accounts", len(b.requests))
	}
	at += 30
	b.Allow(9)
	if _, ok := b.requests[7]; ok || len(b.requests) != 2 {
		t.Errorf("a minute on, holds %v", b.requests)
	}
	at++
	if b.Allow(9) {
		t.Error("the dropping lost a counting account's minute")
	}
	b.Allow(10)
	if _, ok := b.requests[8]; !ok {
		t.Error("swept again within the minute")
	}
}
