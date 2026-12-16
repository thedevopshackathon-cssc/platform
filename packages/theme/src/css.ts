import type { ThemePack } from './schema.ts';

// "textSecondary" becomes "text-secondary".
function toKebabCase(name: string): string
{
  return name.replace(/[A-Z]/g, (letter) => `-${letter.toLowerCase()}`);
}

// Turns a theme pack into CSS: font-face rules plus one :root block of
// variables. Components only ever read these variables.
export function themeToCss(
  theme: ThemePack,
  assetBase: string,
): string
{
  // Step 1: font-face rules for the self-hosted fonts.
  const fontFaces = theme.fonts
    .map((font) =>
    {
      const lines = [
        `font-family: "${font.family}";`,
        'font-style: normal;',
        'font-display: swap;',
        `font-weight: ${font.weight};`,
      ];

      if (font.stretch)
      {
        lines.push(`font-stretch: ${font.stretch};`);
      }

      lines.push(`src: url("${assetBase}theme/fonts/${font.file}") format("woff2");`);

      return `@font-face { ${lines.join(' ')} }`;
    })
    .join('\n');

  // Step 2: one CSS variable per token.
  const variables: string[] = [`color-scheme: ${theme.mode};`, `font-size: ${theme.tokens.rootFontSize};`];

  for (const [name, value] of Object.entries(theme.tokens.color))
  {
    variables.push(`--color-${toKebabCase(name)}: ${value};`);
  }

  for (const [name, value] of Object.entries(theme.tokens.font))
  {
    variables.push(`--font-${name}: ${value};`);
  }

  for (const [name, value] of Object.entries(theme.tokens.radius))
  {
    variables.push(`--radius-${name}: ${value};`);
  }

  variables.push(`--reveal-radius: ${theme.effects.revealRadius}px;`);

  return `${fontFaces}\n:root { ${variables.join(' ')} }`;
}
