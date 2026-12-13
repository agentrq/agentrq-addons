// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

// The add-ons' web app tests, run with the AgentRQ checkout's own packages:
// scripts/link.sh links its frontend/node_modules here, so vue, vitest and
// every other package is the one copy the app builds with.
import { defineConfig } from 'vitest/config'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  plugins: [vue()],
  test: {
    // The app's api.js reads `window` at module scope.
    environment: 'jsdom',
    include: ['*/frontend/test/**/*.test.js'],
    // agentrq/frontend/test matches too: AgentRQ's own tests run in AgentRQ.
    exclude: ['agentrq/**', 'node_modules/**'],
    css: false,
    coverage: {
      provider: 'v8',
      include: ['*/frontend/**/*.{js,vue}'],
      exclude: ['agentrq/**', '*/frontend/test/**'],
      reporter: ['text', 'lcov'],
      thresholds: { lines: 100, functions: 100, branches: 100, statements: 100 },
    },
  },
})
