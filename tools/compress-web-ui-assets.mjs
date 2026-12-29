// Precompresses the built web-UI assets for the embedded release binary.
//
// The CLI embeds `apps/cli/web-ui/dist/browser` with //go:embed. Compressible
// assets are replaced by a `.gz` sibling so the embedded binary stores only the
// compressed bytes; `webui.Handler` serves them with `Content-Encoding: gzip`
// and falls back to decompressing on the fly when a client does not accept
// gzip. A placeholder-only tree (fresh clone / unit tests) is left untouched.
import { existsSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { gzipSync } from 'node:zlib';

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const distDir = path.join(repoRoot, 'apps', 'cli', 'web-ui', 'dist', 'browser');

// Already-compressed formats (PNG, ICO, WOFF2) are skipped on purpose.
const compressibleExtensions = new Set(['.css', '.html', '.js', '.json', '.mjs', '.svg', '.txt']);

function walk(dir) {
  const entries = [];
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      entries.push(...walk(full));
    } else if (entry.isFile()) {
      entries.push(full);
    }
  }
  return entries;
}

export function compressWebUiAssets() {
  if (!existsSync(distDir)) {
    return { compressed: 0, skipped: true };
  }
  const files = walk(distDir);
  const hasBuiltBundle = files.some(file => /^main-.*\.js$/.test(path.basename(file)));
  if (!hasBuiltBundle) {
    return { compressed: 0, skipped: true };
  }
  let compressed = 0;
  for (const file of files) {
    if (file.endsWith('.gz')) {
      continue;
    }
    if (!compressibleExtensions.has(path.extname(file).toLowerCase())) {
      continue;
    }
    const raw = readFileSync(file);
    const gz = gzipSync(raw, { level: 9 });
    if (gz.length >= raw.length) {
      continue;
    }
    writeFileSync(`${file}.gz`, gz);
    rmSync(file);
    compressed += 1;
  }
  return { compressed, skipped: false };
}

if (process.argv[1] !== undefined && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const result = compressWebUiAssets();
  if (result.skipped) {
    console.log('[web-ui] no built Angular bundle; leaving embedded assets uncompressed');
  } else {
    console.log(`[web-ui] precompressed ${String(result.compressed)} embedded asset(s)`);
  }
}
