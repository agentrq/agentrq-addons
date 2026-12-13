// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package entity

import "testing"

func TestAWebhookErrorSaysWhy(t *testing.T) {
	if e := (&WebhookError{Message: "url must start with https://"}); e.Error() != e.Message {
		t.Errorf("Error() = %q", e.Error())
	}
}
