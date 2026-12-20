import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import '@hackathon/ui/base.css';
import '@hackathon/app-kit/app.css';
import { App } from './App.tsx';
import { CountdownScreen } from './CountdownScreen.tsx';
import './leaderboard.css';

const rootElement = document.getElementById('root');

if (!rootElement)
{
  throw new Error('Missing #root element');
}

// The venue screen lives at /countdown, the standings everywhere else.
const onCountdownPage = window.location.pathname.replace(/\/+$/, '') === '/countdown';

createRoot(rootElement).render(
  <StrictMode>
    {onCountdownPage ? <CountdownScreen /> : <App />}
  </StrictMode>,
);
