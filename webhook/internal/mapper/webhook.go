// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package mapper

import (
	"encoding/json"
	"errors"
	"net/http"

	entity "github.com/agentrq/agentrq-addons/webhook/internal/entity"
	view "github.com/agentrq/agentrq-addons/webhook/internal/view"
	"github.com/gofiber/fiber/v3"
	"github.com/mustafaturan/monoflake"
)

// FromHTTPRequestToWebhookRequestEntity reads a webhook's create or change,
// or nil when the body is not one.
func FromHTTPRequestToWebhookRequestEntity(c fiber.Ctx) *entity.WebhookRequest {
	var v view.WebhookRequest
	if err := json.Unmarshal(c.Body(), &v); err != nil {
		return nil
	}
	return &entity.WebhookRequest{URL: v.URL, Description: v.Description, Events: v.Events, Enabled: v.Enabled}
}

func fromWebhookEntityToView(e entity.Webhook) view.Webhook {
	events := e.Events
	if events == nil {
		events = []string{}
	}
	return view.Webhook{
		ID: monoflake.ID(e.ID).String(), WorkspaceID: monoflake.ID(e.WorkspaceID).String(),
		URL: e.URL, Description: e.Description, Events: events, Enabled: e.Enabled,
		DisabledReason: e.DisabledReason, FailingSince: e.FailingSince, LastDeliveryAt: e.LastDeliveryAt,
		LastStatus: e.LastStatus, CreatedAt: e.CreatedAt, UpdatedAt: e.UpdatedAt, Secret: e.Secret,
		PreviousSecretExpiresAt: e.PrevSecretUntil,
	}
}

// FromWebhookEntityToHTTPResponse answers with one webhook.
func FromWebhookEntityToHTTPResponse(e entity.Webhook) []byte {
	b, _ := json.Marshal(view.WebhookResponse{Webhook: fromWebhookEntityToView(e)})
	return b
}

// FromWebhookEntitiesToHTTPResponse answers with a workspace's webhooks.
func FromWebhookEntitiesToHTTPResponse(es []entity.Webhook) []byte {
	out := make([]view.Webhook, len(es))
	for i, e := range es {
		out[i] = fromWebhookEntityToView(e)
	}
	b, _ := json.Marshal(view.ListWebhooksResponse{Webhooks: out})
	return b
}

// FromWebhookEventTypeEntitiesToHTTPResponse answers with the events a
// webhook may be sent.
func FromWebhookEventTypeEntitiesToHTTPResponse(es []entity.WebhookEventType) []byte {
	out := make([]view.WebhookEventType, len(es))
	for i, e := range es {
		out[i] = view.WebhookEventType{Type: e.Type, Description: e.Description}
	}
	b, _ := json.Marshal(view.WebhookEventTypesResponse{EventTypes: out})
	return b
}

func fromWebhookDeliveryEntityToView(e entity.WebhookDelivery) view.WebhookDelivery {
	return view.WebhookDelivery{
		ID: monoflake.ID(e.ID).String(), MessageID: e.MessageID, EventType: e.EventType, Status: e.Status, CreatedAt: e.CreatedAt,
	}
}

// FromWebhookDeliveryEntityToHTTPResponse answers with one delivery.
func FromWebhookDeliveryEntityToHTTPResponse(e entity.WebhookDelivery) []byte {
	b, _ := json.Marshal(view.WebhookDeliveryResponse{Delivery: fromWebhookDeliveryEntityToView(e)})
	return b
}

// FromWebhookDeliveryEntitiesToHTTPResponse answers with a page of a
// webhook's log.
func FromWebhookDeliveryEntitiesToHTTPResponse(es []entity.WebhookDelivery) []byte {
	out := make([]view.WebhookDelivery, len(es))
	for i, e := range es {
		out[i] = fromWebhookDeliveryEntityToView(e)
	}
	b, _ := json.Marshal(view.ListWebhookDeliveriesResponse{Deliveries: out})
	return b
}

// FromErrorToHTTPResponse is an error's body and status, as the server's
// own routes answer one.
func FromErrorToHTTPResponse(err error) ([]byte, int) {
	code, msg := http.StatusInternalServerError, "internal server error"
	var webhookErr *entity.WebhookError
	switch {
	case errors.Is(err, entity.ErrNotFound):
		code, msg = http.StatusNotFound, "not found"
	case errors.Is(err, entity.ErrConflict):
		code, msg = http.StatusConflict, entity.ErrConflict.Error()
	case errors.As(err, &webhookErr):
		code, msg = http.StatusUnprocessableEntity, webhookErr.Message
		if webhookErr.Throttled {
			code = http.StatusTooManyRequests
		}
	}
	b, _ := json.Marshal(view.ErrorResponse{Error: view.Error{Message: msg, Code: code}})
	return b, code
}
