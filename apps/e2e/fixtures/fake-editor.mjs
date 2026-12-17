#!/usr/bin/env node
/**
 * Fake `$EDITOR` for `dfcli adr edit` in the E2E suite. dfcli word-splits the
 * EDITOR value and appends the ADR path as the last argument, so this script
 * always receives the ADR file as `process.argv[process.argv.length - 1]`.
 *
 * Modes (via FAKE_EDITOR_MODE):
 * - fix-roles (default): replaces the default template's role member
 *   placeholders with valid people.
 * - append: appends FAKE_EDITOR_TEXT to the end of the file body.
 */
import { readFileSync, writeFileSync } from 'node:fs';

const filePath = process.argv[process.argv.length - 1];
if (typeof filePath !== 'string' || !filePath.endsWith('.md')) {
  console.error(`fake-editor: expected an ADR path as last argument, got ${String(filePath)}`);
  process.exit(1);
}

const mode = process.env.FAKE_EDITOR_MODE ?? 'fix-roles';
const original = readFileSync(filePath, 'utf8');

let updated = original;
if (mode === 'fix-roles') {
  updated = original
    .replaceAll('<Full Name>', 'E2E Editor')
    .replaceAll('<email@example.com>', 'editor@example.com')
    // The default template's Relations section contains placeholder links to
    // `related-adr_<uuid>.md`; they never resolve, so a fully green lint
    // requires removing them (the template asks the author to replace ALL
    // placeholder values).
    .replace(/^- \[related-adr\]\(related-adr_<uuid>\.md\).*$/gm, '');
} else if (mode === 'append') {
  const text = process.env.FAKE_EDITOR_TEXT ?? 'Edited by the fake editor.';
  updated = `${original}${text}\n`;
} else {
  console.error(`fake-editor: unknown mode ${mode}`);
  process.exit(1);
}

if (updated === original) {
  console.error('fake-editor: no changes produced; refusing to write');
  process.exit(1);
}
writeFileSync(filePath, updated, 'utf8');
