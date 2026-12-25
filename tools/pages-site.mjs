// Completes the assembled GitHub Pages site with a root sitemap that includes
// the marketing page and every exported ADR, plus a robots.txt pointing at it.
//
// Usage: node tools/pages-site.mjs [site-directory]
// Default site directory: _site
import { existsSync, readFileSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const siteDir = path.resolve(repoRoot, process.argv[2] ?? '_site');
const baseUrl = 'https://romankreisel.github.io/decision-forge';
const adrSitemapPath = path.join(siteDir, 'adr', 'sitemap.xml');

if (!existsSync(adrSitemapPath)) {
  console.error(`[pages:site] missing ADR sitemap: ${adrSitemapPath}`);
  console.error('[pages:site] run `dfcli export site --base-url ...` before assembling the Pages site');
  process.exit(1);
}

const adrSitemap = readFileSync(adrSitemapPath, 'utf8');
const urlEntries = adrSitemap.match(/[ \t]*<url>[\s\S]*?<\/url>/g) ?? [];
if (urlEntries.length === 0) {
  console.error(`[pages:site] no <url> entries found in ${adrSitemapPath}`);
  process.exit(1);
}

const indent = entry => entry.split(/\r?\n/).map(line => `  ${line.trim()}`).join('\n');
const sitemap = [
  '<?xml version="1.0" encoding="UTF-8"?>',
  '<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">',
  `  <url><loc>${baseUrl}/</loc></url>`,
  ...urlEntries.map(indent),
  '</urlset>',
  '',
].join('\n');
writeFileSync(path.join(siteDir, 'sitemap.xml'), sitemap, 'utf8');

// Note: crawlers only read robots.txt at the origin root
// (https://romankreisel.github.io/robots.txt), so this project-path copy is
// advisory. Submit the sitemap in Google Search Console and Bing Webmaster
// Tools to make discovery reliable.
const robots = `User-agent: *\nAllow: /\nSitemap: ${baseUrl}/sitemap.xml\n`;
writeFileSync(path.join(siteDir, 'robots.txt'), robots, 'utf8');
process.stdout.write(
  `[pages:site] wrote sitemap.xml (${urlEntries.length + 1} URLs) and robots.txt\n`,
);
