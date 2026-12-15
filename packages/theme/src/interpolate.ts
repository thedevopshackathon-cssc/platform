const placeholderPattern = /\{\{\s*([\w.]+)\s*\}\}/g;

// Looks up a dotted path such as "vocab.city" inside a plain object.
function lookupPath(
  context: Record<string, unknown>,
  dottedPath: string,
): string
{
  // Step 1: walk the path one segment at a time.
  let current: unknown = context;

  for (const segment of dottedPath.split('.'))
  {
    if (current === null || typeof current !== 'object' || !(segment in current))
    {
      throw new Error(`Unknown placeholder {{${dottedPath}}}. Add the key or fix the spelling.`);
    }

    current = (current as Record<string, unknown>)[segment];
  }

  // Step 2: only plain values can be substituted into text.
  if (typeof current !== 'string' && typeof current !== 'number')
  {
    throw new Error(`Placeholder {{${dottedPath}}} must point to text or a number.`);
  }

  return String(current);
}

// Replaces every {{path}} in a string. Missing keys throw, so a typo in a theme
// pack fails the build instead of printing "undefined" on the public page.
export function interpolate(
  value: string,
  context: Record<string, unknown>,
): string
{
  return value.replace(placeholderPattern, (
_match,
dottedPath: string
) => lookupPath(context, dottedPath));
}

// Applies interpolate() to every string inside any JSON-like value.
export function interpolateDeep<T>(
  value: T,
  context: Record<string, unknown>,
): T
{
  if (typeof value === 'string')
  {
    return interpolate(value, context) as T;
  }

  if (Array.isArray(value))
  {
    return value.map((entry) => interpolateDeep(entry, context)) as T;
  }

  if (value !== null && typeof value === 'object')
  {
    const result: Record<string, unknown> = {};

    for (const [key, entry] of Object.entries(value))
    {
      result[key] = interpolateDeep(entry, context);
    }

    return result as T;
  }

  return value;
}
