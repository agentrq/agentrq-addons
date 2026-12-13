// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package repository

import (
	"context"
	"errors"
	"slices"
	"time"

	"gorm.io/gorm"

	"github.com/agentrq/agentrq-addons/webhook/internal/model"
)

// CreateWebhook stores a webhook.
func (r *repository) CreateWebhook(ctx context.Context, w model.Webhook) error {
	return r.conn(ctx).Create(&w).Error
}

// CountWebhooks counts a workspace's webhooks.
func (r *repository) CountWebhooks(ctx context.Context, workspaceID int64) (int64, error) {
	var n int64
	err := r.conn(ctx).Model(&model.Webhook{}).Where("workspace_id = ?", workspaceID).Count(&n).Error
	return n, err
}

// GetWebhook returns one of a workspace's webhooks, or ErrNotFound.
func (r *repository) GetWebhook(ctx context.Context, id, workspaceID int64) (model.Webhook, error) {
	var w model.Webhook
	err := r.conn(ctx).Where("id = ? AND workspace_id = ?", id, workspaceID).First(&w).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.Webhook{}, ErrNotFound
	}
	return w, err
}

// GetWebhookByID returns a webhook whatever its workspace, or ErrNotFound:
// for the delivery workers, never a request.
func (r *repository) GetWebhookByID(ctx context.Context, id int64) (model.Webhook, error) {
	var w model.Webhook
	err := r.conn(ctx).Where("id = ?", id).First(&w).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.Webhook{}, ErrNotFound
	}
	return w, err
}

// ListWebhooks returns a workspace's webhooks, oldest first.
func (r *repository) ListWebhooks(ctx context.Context, workspaceID int64) ([]model.Webhook, error) {
	var ws []model.Webhook
	err := r.conn(ctx).Where("workspace_id = ?", workspaceID).Order("id asc").Find(&ws).Error
	return ws, err
}

// UpdateWebhook saves what a person may change of a webhook, and returns
// ErrNotFound when it is gone. Its delivery outcome is written only by
// RecordWebhookAttempt.
func (r *repository) UpdateWebhook(ctx context.Context, w model.Webhook) error {
	res := r.conn(ctx).Model(&model.Webhook{}).Where("id = ? AND workspace_id = ?", w.ID, w.WorkspaceID).
		Updates(map[string]any{
			"url": w.URL, "description": w.Description, "events": w.Events, "enabled": w.Enabled,
			"disabled_reason": w.DisabledReason, "failing_since": w.FailingSince, "secret": w.Secret,
			"prev_secret": w.PrevSecret, "prev_secret_until": w.PrevSecretUntil, "updated_at": w.UpdatedAt,
		})
	if res.Error == nil && res.RowsAffected == 0 {
		return ErrNotFound
	}
	return res.Error
}

// DeleteWebhook removes a webhook and its log, and returns ErrNotFound when
// it is gone.
func (r *repository) DeleteWebhook(ctx context.Context, id, workspaceID int64) error {
	return r.conn(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Where("id = ? AND workspace_id = ?", id, workspaceID).Delete(&model.Webhook{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrNotFound
		}
		return tx.Where("webhook_id = ?", id).Delete(&model.WebhookDelivery{}).Error
	})
}

// RecordWebhookAttempt notes an attempt on its webhook: a success clears
// its failure clock, a failure starts it unless it runs. A failure turns
// the webhook off when the clock started before disableBefore, and reports
// true only to the one update that did.
func (r *repository) RecordWebhookAttempt(ctx context.Context, id int64, at time.Time, ok bool, disableBefore time.Time) (bool, error) {
	db := r.conn(ctx)
	if ok {
		return false, db.Model(&model.Webhook{}).Where("id = ?", id).Updates(map[string]any{
			"last_delivery_at": at, "last_status": model.WebhookDeliverySucceeded, "failing_since": nil,
		}).Error
	}
	err := db.Model(&model.Webhook{}).Where("id = ?", id).Updates(map[string]any{
		"last_delivery_at": at, "last_status": model.WebhookDeliveryFailed,
		"failing_since": gorm.Expr("COALESCE(failing_since, ?)", at),
	}).Error
	if err != nil {
		return false, err
	}
	res := db.Model(&model.Webhook{}).
		Where("id = ? AND enabled = ? AND failing_since <= ?", id, true, disableBefore).
		Updates(map[string]any{"enabled": false, "disabled_reason": "failing"})
	return res.RowsAffected > 0, res.Error
}

// CreateWebhookDeliveries stores deliveries.
func (r *repository) CreateWebhookDeliveries(ctx context.Context, ds []model.WebhookDelivery) error {
	if len(ds) == 0 {
		return nil
	}
	return r.conn(ctx).Create(&ds).Error
}

// SetWebhookDeliveryStatus writes a delivery's status.
func (r *repository) SetWebhookDeliveryStatus(ctx context.Context, id int64, status int16) error {
	return r.conn(ctx).Model(&model.WebhookDelivery{}).Where("id = ?", id).Update("status", status).Error
}

// ListWebhookDeliveries returns a page of a webhook's log, newest first,
// before beforeID when it is not 0.
func (r *repository) ListWebhookDeliveries(ctx context.Context, webhookID, beforeID int64, limit int) ([]model.WebhookDelivery, error) {
	q := r.conn(ctx).Where("webhook_id = ?", webhookID)
	if beforeID != 0 {
		q = q.Where("id < ?", beforeID)
	}
	var ds []model.WebhookDelivery
	err := q.Order("id desc").Limit(limit).Find(&ds).Error
	return ds, err
}

// DeleteWebhookDeliveriesBefore deletes the deliveries made before a time.
func (r *repository) DeleteWebhookDeliveriesBefore(ctx context.Context, before time.Time) error {
	return r.conn(ctx).Where("created_at < ?", before).Delete(&model.WebhookDelivery{}).Error
}

// QuietWorkspaces lists the workspaces whose webhooks have all had no
// delivery since a time, for the sweep to check whether each is gone: one
// still being retried needs its webhook.
func (r *repository) QuietWorkspaces(ctx context.Context, quietSince time.Time) ([]int64, error) {
	pending := r.conn(ctx).Model(&model.WebhookDelivery{}).Select("1").
		Where("addon_webhook_webhook_deliveries.webhook_id = addon_webhook_webhooks.id AND addon_webhook_webhook_deliveries.created_at >= ?", quietSince)
	var all, busy []int64
	if err := r.conn(ctx).Model(&model.Webhook{}).Distinct().Pluck("workspace_id", &all).Error; err != nil {
		return nil, err
	}
	if err := r.conn(ctx).Model(&model.Webhook{}).Where("EXISTS (?)", pending).Distinct().Pluck("workspace_id", &busy).Error; err != nil {
		return nil, err
	}
	out := make([]int64, 0, len(all))
	for _, id := range all {
		if !slices.Contains(busy, id) {
			out = append(out, id)
		}
	}
	return out, nil
}

// DeleteWorkspaceWebhooks removes a workspace's webhooks, with their logs:
// for a workspace that is gone. Its delete leaves them, so they are sent the
// workspace.deleted event.
func (r *repository) DeleteWorkspaceWebhooks(ctx context.Context, workspaceID int64) error {
	return r.conn(ctx).Transaction(func(tx *gorm.DB) error {
		ids := tx.Model(&model.Webhook{}).Select("id").Where("workspace_id = ?", workspaceID)
		if err := tx.Where("webhook_id IN (?)", ids).Delete(&model.WebhookDelivery{}).Error; err != nil {
			return err
		}
		return tx.Where("workspace_id = ?", workspaceID).Delete(&model.Webhook{}).Error
	})
}
