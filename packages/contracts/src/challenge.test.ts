import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { describe, expect, it } from 'vitest';
import { exampleDirectory, validateChallengeText } from './challenge';

// Read the worked example once; the negative tests change copies of it.
const exampleFile = join(exampleDirectory, 'gcpd-evidence-api-down.yaml');
const exampleText = readFileSync(exampleFile, 'utf8');

describe('challenge schema', () =>
{
  it('accepts every worked example', () =>
  {
    const exampleNames = readdirSync(exampleDirectory).filter((name) => name.endsWith('.yaml'));

    expect(exampleNames.length).toBeGreaterThan(0);

    exampleNames.forEach((name) =>
    {
      const text = readFileSync(join(exampleDirectory, name), 'utf8');

      expect(validateChallengeText(text), name).toEqual([]);
    });
  });

  it('rejects a misspelt track', () =>
  {
    const problems = validateChallengeText(exampleText.replace('track: linux', 'track: lunix'));

    expect(problems.length).toBeGreaterThan(0);
  });

  it('rejects a do step with no gate', () =>
  {
    const withoutGate = exampleText.replace(/ {4}gate:\n {6}all:\n {8}- \{ service_active: evidence-api \}\n {8}- \{ process_alive: "\{\{squatter_name\}\}" \}\n/, '');
    const problems = validateChallengeText(withoutGate);

    expect(problems.length).toBeGreaterThan(0);
  });

  it('rejects an unknown gate check', () =>
  {
    const problems = validateChallengeText(exampleText.replace('service_active: evidence-api }\n        - { process_alive', 'typed_the_command: x }\n        - { process_alive'));

    expect(problems.length).toBeGreaterThan(0);
  });

  it('rejects weights that do not add up to the points', () =>
  {
    const problems = validateChallengeText(exampleText.replace('points: 25', 'points: 30'));

    expect(problems.some((problem) => problem.message.includes('weights add up'))).toBe(true);
  });

  it('rejects a skipped step number', () =>
  {
    const problems = validateChallengeText(exampleText.replace('  - n: 5\n', '  - n: 6\n'));

    expect(problems.some((problem) => problem.message.includes('expected step number'))).toBe(true);
  });

  it('rejects an em dash in visible copy', () =>
  {
    const problems = validateChallengeText(exampleText.replace('is down"\nstory', 'is down — again"\nstory'));

    expect(problems.length).toBeGreaterThan(0);
  });

  it('rejects an unknown field on a step', () =>
  {
    const problems = validateChallengeText(exampleText.replace('    weight: 1\n', '    weight: 1\n    colour: red\n'));

    expect(problems.length).toBeGreaterThan(0);
  });
});
