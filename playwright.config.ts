import path from 'node:path'
import { defineConfig } from '@playwright/test'
import appConfig from '@tinycld/core/playwright-config'

// Package-scoped Playwright: inherit the app shell's webServer and browser
// config, then point testDir at THIS package's tests/e2e through the
// workspace root's node_modules link. Routing through node_modules (not this
// repo's real path) keeps node resolution walking up into the install where
// @playwright/test lives.
const WS_ROOT = path.resolve(import.meta.dirname, '..')
const TEST_DIR = path.join(
    WS_ROOT,
    'node_modules',
    '@tinycld',
    'books-quickbooks-import',
    'tests',
    'e2e'
)

export default defineConfig({
    ...appConfig,
    testDir: TEST_DIR,
})
