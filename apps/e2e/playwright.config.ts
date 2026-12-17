import { defineConfig } from '@playwright/test';

/**
 * End-to-end suite for DecisionForge: drives the shipped `dfcli` binary
 * (CLI + HTTP API + embedded SPA) against a fresh throwaway project that
 * `setup/global-setup.ts` builds, initializes, and serves.
 *
 * One worker, no full parallelism: `tests/journey.spec.ts` is an ordered
 * user story by design, and the remaining specs share the same project.
 */
export default defineConfig({
  testDir: './tests',
  outputDir: './test-results',
  fullyParallel: false,
  workers: 1,
  forbidOnly: !!process.env.CI,
  timeout: 90_000,
  expect: { timeout: 10_000 },
  reporter: [['list']],
  use: {
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
    video: 'off',
    reducedMotion: 'reduce',
    actionTimeout: 20_000,
    navigationTimeout: 30_000,
  },
  projects: [
    {
      name: 'chromium',
      use: { browserName: 'chromium', locale: 'en-US' },
    },
  ],
  globalSetup: './setup/global-setup.ts',
  globalTeardown: './setup/global-teardown.ts',
});
