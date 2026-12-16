import { existsSync, readdirSync } from 'node:fs';
import { join, resolve } from 'node:path';
import { describe, expect, it } from 'vitest';
import { loadEventConfig } from '@hackathon/config';
import { buildSiteData } from './siteData.ts';
import { contrastRatio } from './contrast.ts';
import { interpolate } from './interpolate.ts';
import { loadTheme } from './load.ts';
import { themeToCss } from './css.ts';

const repoRoot = resolve(import.meta.dirname, '../../..');
const themesDirectory = join(repoRoot, 'themes');
const themeNames = readdirSync(themesDirectory, { withFileTypes: true })
  .filter((entry) => entry.isDirectory() && existsSync(join(themesDirectory, entry.name, 'theme.yaml')))
  .map((entry) => entry.name);

describe(
'interpolate',
() =>
{
  it(
'replaces dotted placeholders',
() =>
  {
    const result = interpolate('Welcome to {{vocab.city}}', { vocab: { city: 'Gotham' } });

    expect(result).toBe('Welcome to Gotham');
  }
);

  it(
'throws on an unknown key instead of printing undefined',
() =>
  {
    expect(() => interpolate('{{vocab.nope}}', { vocab: {} })).toThrow(/Unknown placeholder/);
  }
);

  it(
'leaves single-brace run-time placeholders alone',
() =>
  {
    expect(interpolate('Question {n} of {total}', {})).toBe('Question {n} of {total}');
  }
);
}
);

describe(
'contrastRatio',
() =>
{
  it(
'is 21 for black on white and 1 for identical colours',
() =>
  {
    expect(contrastRatio('#000000', '#FFFFFF')).toBeCloseTo(21, 0);
    expect(contrastRatio('#123456', '#123456')).toBeCloseTo(1, 5);
  }
);
}
);

describe(
'event config',
() =>
{
  it(
'loads and points at a theme that exists',
() =>
  {
    const event = loadEventConfig(join(repoRoot, 'config/event.yaml'));

    expect(themeNames).toContain(event.theme);
  }
);
}
);

describe.each(themeNames)(
'theme pack "%s"',
(themeName) =>
{
  const theme = loadTheme(themesDirectory, themeName);
  const colors = theme.tokens.color;

  it(
'keeps readable text contrast (4.5:1) on the page background',
() =>
  {
    expect(contrastRatio(colors.text, colors.bg)).toBeGreaterThanOrEqual(4.5);
    expect(contrastRatio(colors.textSecondary, colors.bg)).toBeGreaterThanOrEqual(4.5);
    expect(contrastRatio(colors.textSecondary, colors.surface)).toBeGreaterThanOrEqual(4.5);
    expect(contrastRatio(colors.accentText, colors.accent)).toBeGreaterThanOrEqual(4.5);
    expect(contrastRatio(colors.terminalText, colors.terminalBg)).toBeGreaterThanOrEqual(4.5);
  }
);

  it(
'keeps the accent visible (3:1) against the page background',
() =>
  {
    expect(contrastRatio(colors.accent, colors.bg)).toBeGreaterThanOrEqual(3);
  }
);

  it(
'resolves every placeholder into site data',
() =>
  {
    const event = loadEventConfig(join(repoRoot, 'config/event.yaml'));
    const siteData = buildSiteData(event, theme, new Date('2027-01-01T00:00:00Z'));
    const serialised = JSON.stringify(siteData);

    expect(siteData.timeline).toHaveLength(6);
    expect(serialised).not.toMatch(/\{\{/);
    expect(serialised).not.toContain('undefined');
  }
);

  it(
'produces css variables for every colour token',
() =>
  {
    const css = themeToCss(theme, '/');

    expect(css).toContain('--color-bg:');
    expect(css).toContain('--color-accent:');
    expect(css).toContain('--font-display:');
  }
);
}
);
