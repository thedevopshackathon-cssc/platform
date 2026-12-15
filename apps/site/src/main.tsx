import { StrictMode } from 'react';
import { createRoot, hydrateRoot } from 'react-dom/client';
import siteData from 'virtual:site-data';
import { App } from './App.tsx';

const rootElement = document.getElementById('root');

if (!rootElement)
{
  throw new Error('Missing #root element');
}

const app = (
  <StrictMode>
    <App data={siteData} />
  </StrictMode>
);

// Production HTML is pre-rendered, so attach to it. The dev server serves an empty
// root, so render from scratch there.
if (rootElement.firstElementChild)
{
  hydrateRoot(rootElement, app);
}
else
{
  createRoot(rootElement).render(app);
}
