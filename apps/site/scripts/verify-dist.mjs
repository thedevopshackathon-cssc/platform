// Checks the built site the way a visitor with JavaScript switched off would meet it,
// plus the non-functional promises from docs/BRIEF.md section 14 (no tracking, small,
// every string from config). Run after `pnpm build`.
import { existsSync, readFileSync, readdirSync } from 'node:fs';
import { join, resolve } from 'node:path';
import { gzipSync } from 'node:zlib';
import { loadEventConfig } from '../../../packages/config/src/index.ts';
import { loadTheme } from '../../../packages/theme/src/index.ts';

const siteRoot = resolve(import.meta.dirname, '..');
const repoRoot = resolve(siteRoot, '../..');
const distDirectory = join(siteRoot, 'dist');
const failures = [];

function check(
  condition,
  message,
)
{
  if (!condition)
  {
    failures.push(message);
  }
}

if (!existsSync(join(distDirectory, 'index.html')))
{
  console.error('dist/index.html is missing. Run `pnpm build` first.');
  process.exit(1);
}

const html = readFileSync(join(distDirectory, 'index.html'), 'utf8');
const event = loadEventConfig(join(repoRoot, 'config', 'event.yaml'));
const themeName = process.env.HACKATHON_THEME ?? event.theme;
const theme = loadTheme(join(repoRoot, 'themes'), themeName);

const photosDirectory = join(repoRoot, 'CSSC_PHOTOS');
const siteDataPhotoStems = existsSync(photosDirectory)
  ? readdirSync(photosDirectory).filter((name) => /\.(jpe?g|png|webp|avif)$/i.test(name)).map((name) => name.replace(/\.[^.]+$/, ''))
  : [];

// Step 1: structure a screen reader and a search engine rely on.
check((html.match(/<h1[\s>]/g) ?? []).length === 1, 'the page must have exactly one h1');
check(/<header[\s>]/.test(html), 'missing <header> landmark');
check(/<nav[\s>]/.test(html), 'missing <nav> landmark');
check(/<main[\s>]/.test(html), 'missing <main> landmark');
check(/<footer[\s>]/.test(html), 'missing <footer> landmark');
check(/<html lang="en"/.test(html), 'missing lang on <html>');
check(/<title>[^<]+<\/title>/.test(html), 'missing <title>');
check(/<meta name="description" content="[^"]+"/.test(html), 'missing meta description');
check(/<meta property="og:image" content="[^"]+"/.test(html), 'missing og:image');
check(/rel="icon"/.test(html), 'missing favicon link');

// Step 2: pre-rendered content must be present and fully resolved.
check(!html.includes('{{'), 'unreplaced {{placeholder}} found in the HTML');
check(!/>\s*undefined\s*</.test(html) && !html.includes('undefined</'), 'the word "undefined" appears as page text');
check(!html.includes('—'), 'an em dash appears in the HTML');
check(html.includes(event.event.name), 'event name from event.yaml is missing');

for (const track of event.tracks)
{
  check(html.includes(track.name), `track "${track.name}" from event.yaml is missing`);
}

for (const prize of event.prizes)
{
  check(html.includes(prize.title), `prize "${prize.title}" from event.yaml is missing`);
}

for (const entry of event.faq)
{
  check(html.includes(entry.question.replace(/&/g, '&amp;')), `FAQ "${entry.question}" is missing`);
}

for (const milestone of Object.values(theme.copy.milestones))
{
  check(html.includes(milestone.title), `milestone "${milestone.title}" from the theme is missing`);
}

// Step 3: Go to Portal must use the portal address from config.
const portalLinks = html.match(new RegExp(`href="${event.urls.portal.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}"`, 'g')) ?? [];
check(portalLinks.length >= 1, 'Go to Portal buttons must point at urls.portal from event.yaml');

// Step 4: no third-party scripts, styles or fonts (no tracking).
const externalAssets = html.match(/<(?:script|link)[^>]+(?:src|href)="https?:\/\/[^"]+"/g) ?? [];
const allowedExternal = externalAssets.filter((tag) => !/rel="canonical"/.test(tag));
check(allowedExternal.length === 0, `third-party assets found: ${allowedExternal.join(', ')}`);

// Step 5: the theme pack's files were published.
for (const file of [theme.assets.emblem, theme.assets.favicon, theme.assets.social, ...theme.fonts.map((font) => `fonts/${font.file}`)])
{
  check(existsSync(join(distDirectory, 'theme', file)), `dist/theme/${file} was not published`);
}

// The organiser logo from config/assets was published.
if (event.event.committee.logo)
{
  check(existsSync(join(distDirectory, 'event', event.event.committee.logo)), `dist/event/${event.event.committee.logo} was not published`);
}

// Gallery photos were resized and published.
for (const stem of siteDataPhotoStems)
{
  check(existsSync(join(distDirectory, 'event', 'cssc-photos', `${stem}.webp`)), `gallery photo ${stem} was not published`);
}

// Step 6: size budgets, measured gzipped, for slow phone connections.
const assetsDirectory = join(distDirectory, 'assets');
const gzipSize = (extension) =>
  readdirSync(assetsDirectory)
    .filter((name) => name.endsWith(extension))
    .reduce((
total,
name
) => total + gzipSync(readFileSync(join(assetsDirectory, name))).length, 0);

const scriptBytes = gzipSize('.js');
const styleBytes = gzipSize('.css');

check(scriptBytes < 110 * 1024, `JavaScript is ${(scriptBytes / 1024).toFixed(1)} KB gzipped (budget 110 KB)`);
check(styleBytes < 30 * 1024, `CSS is ${(styleBytes / 1024).toFixed(1)} KB gzipped (budget 30 KB)`);

if (failures.length > 0)
{
  console.error(`verify-dist: ${failures.length} problem(s):`);

  for (const failure of failures)
  {
    console.error(`  - ${failure}`);
  }

  process.exit(1);
}

console.log(`verify-dist: ok (theme "${themeName}", JS ${(scriptBytes / 1024).toFixed(1)} KB gz, CSS ${(styleBytes / 1024).toFixed(1)} KB gz).`,);
