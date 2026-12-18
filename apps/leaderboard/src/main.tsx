import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import '@hackathon/ui/base.css';
import '@hackathon/app-kit/app.css';
import { App } from './App.tsx';
import './leaderboard.css';

const rootElement = document.getElementById('root');

if (!rootElement)
{
  throw new Error('Missing #root element');
}

createRoot(rootElement).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
