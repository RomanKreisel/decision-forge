#!/usr/bin/env node
import { spawnSync } from 'node:child_process';

// Semantic-search scale harness: cold vs warm phase breakdown over real ADR
// fixtures and disposable embedding sidecars. Override the sweep with
// DF_SCALE_SIZES, DF_SCALE_VECTOR_DIM, DF_SCALE_BODY_BYTES, or DF_SCALE_REPORT.
const sizes = process.env.DF_SCALE_SIZES ?? '10,100,1000,10000';
const timeout = process.env.DF_SCALE_TIMEOUT ?? '0';
const result = spawnSync(
  'go',
  ['test', './apps/cli/internal/ops', '-run', '^TestScaleSemanticIndex$', '-count=1', '-v', '-timeout', timeout],
  {
    stdio: 'inherit',
    env: { ...process.env, DF_SCALE_SIZES: sizes },
  },
);
if (result.error !== undefined) {
  console.error(result.error);
  process.exit(1);
}
process.exit(result.status ?? 1);
