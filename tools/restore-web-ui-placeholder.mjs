// Restore the tracked web-UI placeholder after a build.
//
// `apps/cli/web-ui/dist/browser/index.html` is tracked so a fresh clone can run
// `go test ./...` and `go build ./...` before the Angular app is built. An
// Angular build overwrites it with the real index; this script keeps the
// working tree clean without changing the already-built `dfcli` binary.
import { copyFileSync, existsSync, mkdirSync, readdirSync, rmSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const source = join(root, 'tools', 'web-ui-placeholder.html');
const targetDir = join(root, 'apps', 'cli', 'web-ui', 'dist', 'browser');
const target = join(targetDir, 'index.html');

if (!existsSync(source)) {
  console.error(`[web-ui] placeholder missing: ${source}`);
  process.exit(1);
}

// Remove the build output so `npm run dev` notices that the real bundle is
// missing (it looks for Angular's hashed main-*.js entry) and rebuilds it.
if (existsSync(targetDir)) {
  for (const entry of readdirSync(targetDir)) {
    rmSync(join(targetDir, entry), { recursive: true, force: true });
  }
}
mkdirSync(targetDir, { recursive: true });
copyFileSync(source, target);
console.log(`[web-ui] restored placeholder ${target}`);
