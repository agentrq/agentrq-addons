// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package controller

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	zlog "github.com/rs/zerolog/log"
)

// held keeps the jobs taken off a queue and not yet done, one file each in
// a folder: a queue gives a job up when it is taken, and one may wait hours
// to be due, so a crash or a stop would lose it otherwise. A start resumes
// each at its own due time, never at the back of its queue.
//
// A crash just after a job is taken can leave it both on its queue and
// here, and one during an attempt can make it again: a receiver drops what
// it has seen by its webhook-id.
type held struct {
	dir string
	mu  sync.Mutex
	// in are the jobs held now, by file name, so a job is held once.
	in map[string]bool
}

func newHeld(dir string) *held { return &held{dir: dir, in: map[string]bool{}} }

// heldSuffix marks a held job's file; one being written has tmpSuffix too.
const (
	heldSuffix = ".job"
	tmpSuffix  = ".tmp"
)

// heldName is a job's file: its delivery, attempt and due time, which a
// job sent later with the same attempt does not share.
func heldName(j job) string {
	return strconv.FormatInt(j.id, 10) + "-" + strconv.Itoa(int(j.attempts)) + "-" + strconv.FormatInt(j.due.UnixNano(), 10) + heldSuffix
}

// hold writes a job's file, and reports false for a job held already. A
// file that cannot be written is logged, and the job goes on unheld.
func (h *held) hold(j job) bool {
	name := heldName(j)
	h.mu.Lock()
	if h.in[name] {
		h.mu.Unlock()
		return false
	}
	h.in[name] = true
	h.mu.Unlock()
	// Written whole, then renamed: a crash never leaves half a job.
	path := filepath.Join(h.dir, name)
	b, err := j.encode()
	if err == nil {
		err = os.WriteFile(path+tmpSuffix, b, 0o600)
	}
	if err == nil {
		err = os.Rename(path+tmpSuffix, path)
	}
	if err != nil {
		zlog.Error().Err(err).Int64("deliveryID", j.id).Msg("[webhook] failed to hold a delivery on disk")
	}
	return true
}

// done removes a job's file, once its attempt is made or its next queued.
func (h *held) done(j job) {
	name := heldName(j)
	if err := os.Remove(filepath.Join(h.dir, name)); err != nil && !os.IsNotExist(err) {
		zlog.Error().Err(err).Int64("deliveryID", j.id).Msg("[webhook] failed to remove a held delivery")
	}
	h.mu.Lock()
	delete(h.in, name)
	h.mu.Unlock()
}

// load returns the jobs a last run held, and holds them again. A file that
// is not a whole job is removed.
func (h *held) load() []job {
	entries, err := os.ReadDir(h.dir)
	if err != nil {
		zlog.Error().Err(err).Msg("[webhook] failed to read the held deliveries")
		return nil
	}
	var out []job
	for _, e := range entries {
		path := filepath.Join(h.dir, e.Name())
		b, err := os.ReadFile(path)
		j, ok := decodeJob(b)
		if err != nil || !ok || !strings.HasSuffix(e.Name(), heldSuffix) || heldName(j) != e.Name() {
			_ = os.RemoveAll(path)
			continue
		}
		h.mu.Lock()
		h.in[e.Name()] = true
		h.mu.Unlock()
		out = append(out, j)
	}
	return out
}
