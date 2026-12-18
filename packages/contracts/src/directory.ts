import { existsSync, readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { parse } from 'yaml';
import { validateChallengeText, type ChallengeProblem } from './challenge';

// Repository root, three folders above this file.
const repositoryRoot = fileURLToPath(new URL('../../../', import.meta.url));

// The private repository sits next to the platform repository.
export const privateChallengesDirectory = join(repositoryRoot, '..', 'challenges-private');

// Vocab keys that exist in EVERY theme pack, so a challenge re-skins cleanly with any of them.
export function loadVocabKeys(): string[]
{
  const themesDirectory = join(repositoryRoot, 'themes');
  const keySets = readdirSync(themesDirectory, { withFileTypes: true })
    .filter((entry) => entry.isDirectory() && existsSync(join(themesDirectory, entry.name, 'theme.yaml')))
    .map((entry) =>
    {
      const theme = parse(readFileSync(join(themesDirectory, entry.name, 'theme.yaml'), 'utf8')) as { vocab?: Record<string, string> };

      return Object.keys(theme.vocab ?? {});
    });

  // Keep only keys present in every pack.
  const [firstSet = [], ...otherSets] = keySets;

  return firstSet.filter((key) => otherSets.every((set) => set.includes(key)));
}

// Every .yaml file below a folder, depth first.
export function listYamlFiles(directory: string): string[]
{
  return readdirSync(directory, { withFileTypes: true }).flatMap((entry) =>
  {
    const fullPath = join(directory, entry.name);

    if (entry.isDirectory())
    {
      return entry.name.startsWith('.') ? [] : listYamlFiles(fullPath);
    }

    return entry.name.endsWith('.yaml') ? [fullPath] : [];
  });
}

export type FileProblems = {
  file: string;
  problems: ChallengeProblem[];
};

// Validate a folder of challenge files: shape, semantics, placeholders, file name equals id, unique ids.
export function validateChallengeDirectory(directory: string): FileProblems[]
{
  const vocabKeys = loadVocabKeys();
  const seenIds = new Map<string, string>();
  const results: FileProblems[] = [];

  listYamlFiles(directory).forEach((file) =>
  {
    const text = readFileSync(file, 'utf8');
    const problems = validateChallengeText(text, { vocabKeys });
    const id = (parse(text) as { id?: string } | null)?.id;

    // The file name is the challenge id; ids are never reused.
    if (id && !file.endsWith(`${id}.yaml`))
    {
      problems.push({ where: '/id', message: `file name does not match id ${id}` });
    }

    if (id && seenIds.has(id))
    {
      problems.push({ where: '/id', message: `id ${id} is also used in ${seenIds.get(id)}` });
    }

    if (id)
    {
      seenIds.set(id, file);
    }

    results.push({ file, problems });
  });

  return results;
}
