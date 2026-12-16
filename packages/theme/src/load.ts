import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { parse } from 'yaml';
import { themeSchema, type ThemePack } from './schema.ts';

// Reads themes/<name>/theme.yaml, validates it and checks that every file it
// points at really exists inside the pack.
export function loadTheme(
  themesDirectory: string,
  themeName: string,
): ThemePack
{
  // Step 1: find and read the YAML file.
  const packDirectory = join(themesDirectory, themeName);
  const yamlPath = join(packDirectory, 'theme.yaml');

  if (!existsSync(yamlPath))
  {
    throw new Error(`Theme "${themeName}" not found. Expected ${yamlPath}`);
  }

  const rawValue: unknown = parse(readFileSync(yamlPath, 'utf8'));

  // Step 2: validate the structure.
  const result = themeSchema.safeParse(rawValue);

  if (!result.success)
  {
    const problems = result.error.issues
      .map((issue) => `  - ${issue.path.join('.') || '(root)'}: ${issue.message}`)
      .join('\n');

    throw new Error(`Invalid theme at ${yamlPath}:\n${problems}`);
  }

  // Step 3: confirm every referenced asset file exists.
  const theme = result.data;
  const referencedFiles = [
    theme.assets.logo,
    theme.assets.emblem,
    theme.assets.favicon,
    theme.assets.social,
    theme.assets.waiting,
    theme.assets.mesh,
    ...(theme.assets.portraitLeft ? [theme.assets.portraitLeft] : []),
    ...(theme.assets.portraitRight ? [theme.assets.portraitRight] : []),
    ...theme.fonts.map((font) => `fonts/${font.file}`),
  ];

  for (const relativePath of referencedFiles)
  {
    const assetPath = join(packDirectory, 'assets', relativePath);

    if (!existsSync(assetPath))
    {
      throw new Error(`Theme "${themeName}" references a missing file: ${assetPath}`);
    }
  }

  return theme;
}
