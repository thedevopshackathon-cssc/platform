// Runs after both Vite builds. It renders the React page to HTML once, at build time,
// and writes it into dist/index.html. That is why the page reads correctly with
// JavaScript off, and why it paints fast on a slow phone.
import { readFileSync, writeFileSync, rmSync } from 'node:fs';
import { join, resolve } from 'node:path';
import { pathToFileURL } from 'node:url';

const siteRoot = resolve(import.meta.dirname, '..');
const htmlPath = join(siteRoot, 'dist', 'index.html');
const serverEntry = join(siteRoot, 'dist-ssr', 'entry-server.js');

// Step 1: load the server bundle and render the page.
const { render } = await import(pathToFileURL(serverEntry).href);
const appHtml = render();

// Step 2: put the rendered markup into the built index.html.
const template = readFileSync(htmlPath, 'utf8');

if (!template.includes('<!--app-html-->'))
{
  throw new Error('dist/index.html has no <!--app-html--> marker to fill.');
}

writeFileSync(htmlPath, template.replace('<!--app-html-->', appHtml));

// Step 3: the server bundle is a build tool, not something to publish.
rmSync(join(siteRoot, 'dist-ssr'), { recursive: true, force: true });

console.log(`Prerendered dist/index.html (${appHtml.length} characters of markup).`);
