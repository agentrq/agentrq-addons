// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

//go:build race

package msglinks

// raceOn is whether the race detector is on: it slows reads unevenly, so
// timing them means nothing.
const raceOn = true
