// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

// Package repository reads and writes the webhooks and their logs.
package repository

import (
	"context"

	"gorm.io/gorm"

	"github.com/agentrq/agentrq-addons/webhook/internal/entity"
)

// ErrNotFound is a webhook or delivery that is not there.
var ErrNotFound = entity.ErrNotFound

// ErrConflict is a change to a webhook changed since it was read.
var ErrConflict = entity.ErrConflict

// repository works on the server's database, in the transaction ctx carries.
type repository struct {
	db func(ctx context.Context) *gorm.DB
}

// New returns the repository on db.
func New(db func(ctx context.Context) *gorm.DB) *repository { return &repository{db: db} }

func (r *repository) conn(ctx context.Context) *gorm.DB { return r.db(ctx).WithContext(ctx) }
