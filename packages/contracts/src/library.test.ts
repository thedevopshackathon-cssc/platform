import { existsSync } from 'node:fs';
import { join } from 'node:path';
import { describe, expect, it } from 'vitest';
import { exampleDirectory } from './challenge';
import { privateChallengesDirectory, validateChallengeDirectory } from './directory';

// Report problems as readable lines so a failure names the file and the field.
function describeProblems(directory: string): string[]
{
  return validateChallengeDirectory(directory).flatMap((result) =>
    result.problems.map((problem) => `${result.file} ${problem.where}: ${problem.message}`));
}

describe('challenge libraries', () =>
{
  it('public examples pass every check including placeholders', () =>
  {
    expect(describeProblems(exampleDirectory)).toEqual([]);
  });

  // The real challenges live in the private repository and are skipped where it is not checked out.
  it.skipIf(!existsSync(privateChallengesDirectory))('private challenges pass every check', () =>
  {
    // Every track folder: linux, docker, kubernetes, cicd, networking and incident.
    for (const track of ['linux', 'docker', 'kubernetes', 'cicd', 'networking', 'incident'])
    {
      expect(describeProblems(join(privateChallengesDirectory, track))).toEqual([]);
    }
  });
});
