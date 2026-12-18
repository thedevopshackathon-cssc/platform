import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import Ajv2020 from 'ajv/dist/2020.js';
import { parse } from 'yaml';
import { answerTemplates } from './templates';

// Location of the JSON Schema that every challenge file must satisfy.
const schemaPath = fileURLToPath(
  new URL('../../../content/challenges/challenge.schema.json', import.meta.url),
);

// Location of the worked examples that the tests validate.
export const exampleDirectory = fileURLToPath(
  new URL('../../../content/challenges/_example/', import.meta.url),
);

// Compile the schema once; Ajv reports every problem rather than the first one.
// strictRequired is off because the schema uses "not required" rules for fields defined in sibling branches.
const ajv = new Ajv2020({ allErrors: true, strict: true, strictRequired: false, allowUnionTypes: true });
const validateShape = ajv.compile(JSON.parse(readFileSync(schemaPath, 'utf8')));

export type ChallengeProblem = {
  where: string;
  message: string;
};

// The shape of a parsed challenge that the semantic checks need.
type ChallengeLike = {
  points: number;
  steps: Array<{
    n: number;
    kind: string;
    weight: number;
    options?: string[];
    answer?: string;
    answer_from?: string;
  }>;
  track: string;
  difficulty: string;
  rounds: number[];
  backend: string;
  seed_vars?: Record<string, unknown>;
};

// Things outside the file that the checks compare against.
export type ChallengeContext = {
  // Keys of vocab in every theme pack; {{vocab.key}} must exist in all of them.
  vocabKeys: string[];
};

// Check one challenge file's text. Returns an empty list when it is valid.
export function validateChallengeText(
  yamlText: string,
  context?: ChallengeContext,
): ChallengeProblem[]
{
  // Parse the YAML; a syntax error is reported as a single problem.
  let parsed: unknown;

  try
  {
    parsed = parse(yamlText);
  }
  catch (error)
  {
    return [{ where: '(file)', message: `YAML syntax error: ${(error as Error).message}` }];
  }

  // Check the shape against the JSON Schema.
  if (!validateShape(parsed))
  {
    return (validateShape.errors ?? []).map((error) => ({
      where: error.instancePath || '(root)',
      message: error.message ?? 'invalid',
    }));
  }

  // The shape is right, so run the rules a schema cannot express.
  return validateSemantics(
    parsed as ChallengeLike,
    context,
  );
}

// Rules a JSON Schema cannot express: numbering, weights and step counts.
export function validateSemantics(
  challenge: ChallengeLike,
  context?: ChallengeContext,
): ChallengeProblem[]
{
  const problems: ChallengeProblem[] = [];

  // Steps are numbered 1, 2, 3 and so on with no gaps or repeats.
  challenge.steps.forEach((
    step,
    stepIndex,
  ) =>
  {
    if (step.n !== stepIndex + 1)
    {
      problems.push({
        where: `/steps/${stepIndex}/n`,
        message: `expected step number ${stepIndex + 1}, found ${step.n}`,
      });
    }
  });

  // Step weights add up to the challenge points.
  const weightTotal = challenge.steps.reduce((
    total,
    step,
  ) => total + step.weight, 0);

  if (weightTotal !== challenge.points)
  {
    problems.push({
      where: '/steps',
      message: `step weights add up to ${weightTotal} but points is ${challenge.points}`,
    });
  }

  // 10 to 15 steps, except 6 to 8 for easy challenges.
  const stepCount = challenge.steps.length;
  const isShortAllowed = challenge.difficulty === 'easy';
  const isInRange = (stepCount >= 10 && stepCount <= 15) || (isShortAllowed && stepCount >= 6 && stepCount <= 8);

  if (!isInRange)
  {
    problems.push({
      where: '/steps',
      message: `${stepCount} steps is outside 10 to 15 (6 to 8 for easy challenges)`,
    });
  }

  // Do steps cannot be skipped, so a challenge needs at least one do step unless it is incident triage.
  const hasDoStep = challenge.steps.some((step) => step.kind === 'do');

  if (!hasDoStep && challenge.track !== 'incident')
  {
    problems.push({ where: '/steps', message: 'a non-incident challenge needs at least one do step' });
  }

  // Answer steps name a known template and, when options exist, the literal answer is one of them.
  challenge.steps.forEach((
    step,
    stepIndex,
  ) =>
  {
    if (step.kind === 'answer' && step.answer_from)
    {
      const templateName = step.answer_from.split('(')[0] ?? '';

      if (!(answerTemplates as readonly string[]).includes(templateName))
      {
        problems.push({ where: `/steps/${stepIndex}/answer_from`, message: `unknown answer template ${templateName}` });
      }
    }

    if (step.options && step.answer !== undefined && !step.options.includes(step.answer))
    {
      problems.push({ where: `/steps/${stepIndex}/answer`, message: 'the literal answer is not one of the options' });
    }
  });

  // Linux challenges run in the simulator in round 1.
  if (challenge.track === 'linux' && challenge.backend !== 'simulator' && challenge.backend !== 'runner')
  {
    problems.push({ where: '/backend', message: 'a linux challenge needs a terminal backend' });
  }

  // Every {{placeholder}} is a theme vocab key or a seed variable of this challenge.
  if (context)
  {
    problems.push(...checkPlaceholders(
      challenge,
      context,
    ));
  }

  return problems;
}

// Collect every string in a parsed value, with its path.
function collectStrings(
  value: unknown,
  path: string,
  found: Array<{ path: string; text: string }>,
): void
{
  if (typeof value === 'string')
  {
    found.push({ path, text: value });
  }
  else if (Array.isArray(value))
  {
    value.forEach((
      item,
      itemIndex,
    ) => collectStrings(item, `${path}/${itemIndex}`, found));
  }
  else if (value && typeof value === 'object')
  {
    Object.entries(value).forEach(([key, child]) => collectStrings(child, `${path}/${key}`, found));
  }
}

// Report placeholders that resolve to nothing.
function checkPlaceholders(
  challenge: ChallengeLike,
  context: ChallengeContext,
): ChallengeProblem[]
{
  const problems: ChallengeProblem[] = [];
  const strings: Array<{ path: string; text: string }> = [];
  const seedNames = Object.keys(challenge.seed_vars ?? {});

  collectStrings(challenge, '', strings);

  strings.forEach(({ path, text }) =>
  {
    // Placeholders may be nested ("{{vocab.x}}" inside a seed pick), so match each one.
    for (const match of text.matchAll(/\{\{\s*([a-z_.0-9]+)\s*\}\}/g))
    {
      const name = match[1] ?? '';
      const isVocab = name.startsWith('vocab.');
      // {{i}} is the loop counter of a repeated user, not a seed variable.
      const isKnown = isVocab ? context.vocabKeys.includes(name.slice(6)) : (name === 'i' || seedNames.includes(name));

      if (!isKnown)
      {
        problems.push({ where: path, message: `placeholder {{${name}}} is not a ${isVocab ? 'vocab key in every theme pack' : 'seed variable'}` });
      }
    }
  });

  return problems;
}
