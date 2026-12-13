// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package controller

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/agentrq/agentrq/backend/addon"
)

// The Standard Webhooks spec's own example, which every receiver library
// verifies.
func TestSignatureMatchesTheStandardWebhooksExample(t *testing.T) {
	got, err := signature("whsec_MfKQ9r8GKYqrTwjUPD8ILPZIo2LaLaSw", "msg_p5jXN8AQM9LWM0D4loKWxJek", 1614265330, []byte(`{"test": 2432232314}`))
	if err != nil || got != "v1,g0hM9SsE+OTPJTGt/tmIKtSyZlE3uFJELVlNIOLJ1OE=" {
		t.Fatalf("signature = %q, %v", got, err)
	}
}

func TestSignaturesSignWithEverySecret(t *testing.T) {
	a, b := newSecret(), newSecret()
	got, err := signatures([]string{a, b}, "msg_1", 1, []byte("{}"))
	sa, _ := signature(a, "msg_1", 1, []byte("{}"))
	sb, _ := signature(b, "msg_1", 1, []byte("{}"))
	if err != nil || got != sa+" "+sb {
		t.Fatalf("signatures = %q, %v", got, err)
	}
	if _, err := signatures([]string{a, "whsec_!!"}, "msg_1", 1, nil); err != errBadSecret {
		t.Errorf("a malformed secret: err = %v", err)
	}
	if _, err := signature("whsec_", "m", 1, nil); err != errBadSecret {
		t.Errorf("an empty key: err = %v", err)
	}
}

func TestNewSecretIsAPrefixedKey(t *testing.T) {
	s := newSecret()
	if !strings.HasPrefix(s, secretPrefix) {
		t.Fatalf("secret = %q", s)
	}
	k, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(s, secretPrefix))
	if err != nil || len(k) != secretBytes {
		t.Fatalf("key = %d bytes, %v", len(k), err)
	}
	if newSecret() == s {
		t.Error("two secrets are the same")
	}
}

func TestOnlyTheServersEventsAreSent(t *testing.T) {
	for typ, want := range map[string]int16{
		"task.created": 1, "workspace.merged": 16, "session.inputRequested": 37, "workspace.gitSyncPushed": 40,
		TestEventType: 0, VerificationEventType: 0, "ui.search": 0, "": 0,
	} {
		if code, ok := sent(typ); code != want || ok != (want != 0) {
			t.Errorf("sent(%q) = %d, %v", typ, code, ok)
		}
	}
}

// Every event the server lists is given a code, so an event added there
// fails here until it has one, and none is kept that the server dropped.
func TestEveryServerEventHasACode(t *testing.T) {
	server := map[string]bool{}
	for _, e := range addon.EventTypes() {
		server[e.Type] = true
		if _, ok := sent(e.Type); !ok {
			t.Errorf("the server's %q has no code", e.Type)
		}
	}
	for typ := range codes {
		if !server[typ] && typ != TestEventType && typ != VerificationEventType {
			t.Errorf("%q has a code but the server does not send it", typ)
		}
	}
}

// A delivery stores its event's code, so a code names one event, for good.
func TestEachEventHasACodeOfItsOwn(t *testing.T) {
	if len(eventNames) != len(codes) {
		t.Fatalf("%d codes for %d events", len(eventNames), len(codes))
	}
	for code, typ := range eventNames {
		if code <= 0 || typ == "" {
			t.Errorf("code %d names %q", code, typ)
		}
	}
	for code, typ := range map[int16]string{1: "task.created", 18: "workspace.deleted", 39: "session.ended", 40: "workspace.gitSyncPushed", 41: TestEventType, 42: VerificationEventType} {
		if eventNames[code] != typ {
			t.Errorf("code %d names %q, not %q: a stored delivery would change its event", code, eventNames[code], typ)
		}
	}
}

func TestTheCatalogListsEveryEventOnceInTheServersOrder(t *testing.T) {
	server := addon.EventTypes()
	if len(catalog) != len(server)+2 {
		t.Fatalf("catalog has %d events, want the server's %d and two more", len(catalog), len(server))
	}
	for i, e := range server {
		if catalog[i].Type != e.Type || catalog[i].Description != e.Description {
			t.Errorf("catalog[%d] = %+v, want %+v", i, catalog[i], e)
		}
	}
	if catalog[len(server)].Type != TestEventType || catalog[len(server)+1].Type != VerificationEventType {
		t.Errorf("the page's events: %+v", catalog[len(server):])
	}
	seen := map[string]bool{}
	for _, e := range catalog {
		ns, name, ok := strings.Cut(e.Type, ".")
		if !ok || ns == "" || name == "" || strings.ToLower(name[:1]) != name[:1] || strings.ContainsAny(name, "_-.") {
			t.Errorf("%q is not namespace.camelCasePastTense", e.Type)
		}
		if seen[e.Type] {
			t.Errorf("%q is listed twice", e.Type)
		}
		if e.Description == "" {
			t.Errorf("%q has no description", e.Type)
		}
		seen[e.Type] = true
	}
	if !knownEvents["task.*"] || !knownEvents["*"] || !knownEvents["task.created"] || knownEvents["task.nope"] {
		t.Error("knownEvents misses a namespace, the wildcard or an event")
	}
}

func TestSubscriptionWants(t *testing.T) {
	all := newSubscription([]string{"*"})
	ns := newSubscription([]string{"task.*", "pano.created"})
	for _, tc := range []struct {
		s    subscription
		typ  string
		want bool
	}{
		{all, "session.ended", true},
		{ns, "task.completed", true},
		{ns, "pano.created", true},
		{ns, "pano.updated", false},
		{ns, "workspace.updated", false},
	} {
		if got := tc.s.wants(tc.typ); got != tc.want {
			t.Errorf("wants(%q) = %v", tc.typ, got)
		}
	}
}

func TestJobsRoundTrip(t *testing.T) {
	j := job{message: message{id: 42, webhookID: 7, event: 41, payload: []byte(`{"a":1}`)}, attempts: 3, due: time.Unix(0, 1_700_000_000_123)}
	b, _ := j.encode()
	got, ok := decodeJob(b)
	if !ok || got.id != 42 || got.webhookID != 7 || got.event != 41 || string(got.payload) != `{"a":1}` ||
		got.attempts != 3 || !got.due.Equal(j.due) {
		t.Fatalf("decode = %+v, %v", got, ok)
	}
	if _, ok := decodeJob(make([]byte, jobHeader-1)); ok {
		t.Error("a short job decoded")
	}
	empty, _ := job{message: message{id: 1}}.encode()
	if got, ok := decodeJob(empty); !ok || len(got.payload) != 0 {
		t.Errorf("an empty payload = %+v, %v", got, ok)
	}
}

func TestTruncateCutsAtARune(t *testing.T) {
	if got := truncate("héllo", 2); got != "h" {
		t.Errorf("truncate = %q", got)
	}
	if got := truncate("abc", 5); got != "abc" {
		t.Errorf("truncate = %q", got)
	}
}
