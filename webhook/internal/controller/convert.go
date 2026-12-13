// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package controller

import (
	"encoding/json"
	"time"

	entity "github.com/agentrq/agentrq-addons/webhook/internal/entity"
	"github.com/agentrq/agentrq-addons/webhook/internal/model"
	"github.com/mustafaturan/monoflake"
)

func idString(id int64) string { return monoflake.ID(id).String() }

func statusName(s int16) string {
	switch s {
	case model.WebhookDeliverySucceeded:
		return "succeeded"
	case model.WebhookDeliveryFailed:
		return "failed"
	}
	return ""
}

func toEntity(w model.Webhook) entity.Webhook {
	var events []string
	_ = json.Unmarshal([]byte(w.Events), &events) // written by apply, a JSON list
	out := entity.Webhook{
		ID: w.ID, WorkspaceID: w.WorkspaceID, URL: w.URL, Description: w.Description, Events: events,
		Enabled: w.Enabled, DisabledReason: w.DisabledReason, FailingSince: w.FailingSince,
		LastDeliveryAt: w.LastDeliveryAt, LastStatus: statusName(w.LastStatus),
		CreatedAt: w.CreatedAt, UpdatedAt: w.UpdatedAt,
	}
	if w.PrevSecret != "" {
		out.PrevSecretUntil = w.PrevSecretUntil
	}
	return out
}

func toDeliveryEntity(d model.WebhookDelivery) entity.WebhookDelivery {
	return entity.WebhookDelivery{
		ID: d.ID, MessageID: message{id: d.ID}.messageID(), EventType: eventNames[d.EventType],
		Status: int(d.Status), CreatedAt: d.CreatedAt,
	}
}

// envelope is a message's body as Standard Webhooks writes one.
func envelope(typ string, at time.Time, data any) ([]byte, error) {
	return json.Marshal(struct {
		Type      string    `json:"type"`
		Timestamp time.Time `json:"timestamp"`
		Data      any       `json:"data"`
	}{typ, at.UTC(), data})
}
