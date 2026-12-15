// Address of a file in the active theme pack. The build publishes the pack's
// assets folder at <base>/theme/.
export function themeAsset(file: string): string
{
  return `${import.meta.env.BASE_URL}theme/${file}`;
}
