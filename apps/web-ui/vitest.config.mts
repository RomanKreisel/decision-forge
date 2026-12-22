// Vitest configuration for the Angular unit-test builder.
//
// The builder owns the Angular/Vite plugins; this file only caps the worker
// pool and the per-test deadline. Vitest otherwise uses one worker per CPU,
// and when the gate runs the Go test suite and the linters in parallel the
// jsdom workers starve: tests that normally finish in milliseconds can miss a
// 5 s deadline. Four workers keep the suite deterministic, and the looser
// deadline absorbs scheduling pauses without hiding real hangs.
import { defineConfig } from 'vitest/config';

export default defineConfig({
  test: {
    maxWorkers: 4,
    // The gate runs the Go tests and linters in parallel; a 5 s default made
    // otherwise-fast Angular tests time out under that load.
    testTimeout: 15_000,
    hookTimeout: 15_000,
    coverage: {
      // Istanbul resolves Angular's compiled decorators, while V8 coverage
      // skipped an untested component during source-map remapping.
      provider: 'istanbul',
      // Keep the report at apps/web-ui/coverage so tools/coverage-web-summary.mjs
      // and the CI artifact upload have one stable location.
      reportsDirectory: 'coverage',
      // Keep the quality gate in sync with tools/coverage-web-summary.mjs:
      // unit tests fail when front-end statement coverage drops below 75%.
      thresholds: {
        statements: 75,
      },
    },
  },
});
