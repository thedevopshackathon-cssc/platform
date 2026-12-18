import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { BrowserRouter } from 'react-router-dom';
import '@hackathon/ui/base.css';
import '@hackathon/app-kit/app.css';
import '@xterm/xterm/css/xterm.css';
import { App } from './App.tsx';
import { SessionProvider } from './session.tsx';
import './portal.css';

const rootElement = document.getElementById('root');

if (!rootElement)
{
  throw new Error('Missing #root element');
}

createRoot(rootElement).render(
  <StrictMode>
    <BrowserRouter>
      <SessionProvider>
        <App />
      </SessionProvider>
    </BrowserRouter>
  </StrictMode>,
);
