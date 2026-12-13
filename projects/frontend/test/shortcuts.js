// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

// The add-on's shortcuts handed to the app's table, as src/addons.js does
// for every add-on the bundle holds: imported by the tests that press them.
import { addShortcutGroups } from '../../../agentrq/frontend/src/composables/useKeyboardShortcuts';
import projects from '../index.js';

addShortcutGroups(projects.shortcutGroups);
