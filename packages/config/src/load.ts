import { readFileSync } from 'node:fs';
import { parse } from 'yaml';
import { eventSchema, type EventConfig } from './schema.ts';

// Reads and validates config/event.yaml. Fails loudly with every problem listed,
// so a committee member editing the file sees exactly which key is wrong.
export function loadEventConfig(filePath: string): EventConfig
{
  // Step 1: read the YAML file from disk.
  const rawText = readFileSync(filePath, 'utf8');
  const rawValue: unknown = parse(rawText);

  // Step 2: validate it against the schema.
  const result = eventSchema.safeParse(rawValue);

  if (!result.success)
  {
    const problems = result.error.issues
      .map((issue) => `  - ${issue.path.join('.') || '(root)'}: ${issue.message}`)
      .join('\n');

    throw new Error(`Invalid event config at ${filePath}:\n${problems}`);
  }

  return result.data;
}
