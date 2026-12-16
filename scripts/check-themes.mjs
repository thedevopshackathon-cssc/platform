// Builds and verifies the public site once for EVERY theme pack in themes/, so a
// broken or incomplete theme fails here instead of on event day. The active theme
// (the one named in config/event.yaml) is built last, so dist/ ends up ready to publish.
import { spawnSync } from 'node:child_process';
import { existsSync, readdirSync } from 'node:fs';
import { join, resolve } from 'node:path';
import { loadEventConfig } from '../packages/config/src/index.ts';

const repoRoot = resolve(import.meta.dirname, '..');
const activeTheme = loadEventConfig(join(repoRoot, 'config', 'event.yaml')).theme;
const themeNames = readdirSync(join(repoRoot, 'themes'), { withFileTypes: true })
  .filter((entry) => entry.isDirectory() && existsSync(join(repoRoot, 'themes', entry.name, 'theme.yaml')))
  .map((entry) => entry.name);
const ordered = [...themeNames.filter((name) => name !== activeTheme), activeTheme];

for (const themeName of ordered)
{
  console.log(`\n== theme "${themeName}" ==`);

  for (const script of ['build', 'verify'])
  {
    const result = spawnSync(
      'pnpm',
      ['--filter', '@hackathon/site', script],
      {
        cwd: repoRoot,
        stdio: 'inherit',
        shell: process.platform === 'win32',
        env: { ...process.env, HACKATHON_THEME: themeName },
      },
    );

    if (result.status !== 0)
    {
      console.error(`Theme "${themeName}" failed at "${script}".`);
      process.exit(result.status ?? 1);
    }
  }
}

console.log(`\nAll ${ordered.length} theme packs build and verify. Active theme: ${activeTheme}.`);
