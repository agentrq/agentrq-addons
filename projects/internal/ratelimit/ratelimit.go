// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

// Package ratelimit holds back an account doing one kind of thing too fast:
// AgentRQ's own budget, copied, since an add-on imports none of its
// internals.
package ratelimit

import (
	"sync"
	"time"
)

// rotatingBucket counts the last minute's requests, a bucket a second.
type rotatingBucket struct {
	LastUpdate int64
	Buckets    [60]uint8
}

// Budget is a budget of its own for one kind of thing each account does:
// at most one a second and perMinute a minute.
type Budget struct {
	mu        sync.Mutex
	perMinute int
	requests  map[int64]*rotatingBucket
	now       func() int64
	// swept is when accounts idle for a minute were last dropped.
	swept int64
}

// NewBudget is a budget of perMinute a minute; 0 is no limit, not even one
// a second.
func NewBudget(perMinute int) *Budget {
	return &Budget{perMinute: perMinute, requests: make(map[int64]*rotatingBucket), now: func() int64 { return time.Now().Unix() }}
}

// Allow spends one of the account's budget, false when it is spent.
func (b *Budget) Allow(userID int64) bool {
	if b.perMinute <= 0 {
		return true
	}
	b.mu.Lock()
	defer b.mu.Unlock()

	now := b.now()
	if now-b.swept >= 60 {
		// An account idle for a minute has nothing left to count: at most
		// once a minute, so the map holds only the accounts of the last two.
		for id, rb := range b.requests {
			if now-rb.LastUpdate >= 60 {
				delete(b.requests, id)
			}
		}
		b.swept = now
	}
	rb, ok := b.requests[userID]
	if !ok {
		rb = &rotatingBucket{}
		b.requests[userID] = rb
	}
	return allow(rb, now, 1, b.perMinute)
}

func allow(rb *rotatingBucket, now int64, maxSec int, maxMin int) bool {
	// Clear the buckets of the seconds gone by.
	diff := now - rb.LastUpdate
	if diff >= 60 {
		rb.Buckets = [60]uint8{}
	} else if diff > 0 {
		for t := rb.LastUpdate + 1; t <= now; t++ {
			rb.Buckets[t%60] = 0
		}
	}
	if rb.Buckets[now%60] >= uint8(maxSec) {
		return false
	}
	var sum int
	for _, count := range rb.Buckets {
		sum += int(count)
	}
	if sum >= maxMin {
		return false
	}
	rb.Buckets[now%60]++
	rb.LastUpdate = now
	return true
}
