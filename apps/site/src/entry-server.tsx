import { renderToString } from 'react-dom/server';
import siteData from 'virtual:site-data';
import { App } from './App.tsx';

// Called once at build time by scripts/prerender.mjs.
export function render(): string
{
  return renderToString(<App data={siteData} />);
}
