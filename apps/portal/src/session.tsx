import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react';
import { ApiError, unwrap, type Schemas } from '@hackathon/api-client';
import { openEventStream } from '@hackathon/app-kit';
import { api } from './api.ts';

type Me = Schemas['Me'];

type SessionState = {
  status: 'loading' | 'anonymous' | 'authed';
  me: Me | null;
  refresh: () => Promise<void>;
  logIn: (email: string, password: string) => Promise<void>;
  logOut: () => Promise<void>;
};

const SessionContext = createContext<SessionState | null>(null);

// Knows who is logged in, and keeps the points and rank in the header fresh.
export function SessionProvider({ children }: { children: ReactNode })
{
  const [status, setStatus] = useState<SessionState['status']>('loading');
  const [me, setMe] = useState<Me | null>(null);

  const refresh = useCallback(async () =>
  {
    try
    {
      const current = await unwrap(api.client.GET('/me'));

      api.setCsrfToken(current.csrfToken);
      setMe(current);
      setStatus('authed');
    }
    catch (error)
    {
      if (error instanceof ApiError && error.status === 401)
      {
        setMe(null);
        setStatus('anonymous');

        return;
      }

      throw error;
    }
  }, []);

  // Find out at start-up whether a login cookie is still good.
  useEffect(() =>
  {
    let active = true;

    unwrap(api.client.GET('/me'))
      .then((current) =>
      {
        if (active)
        {
          api.setCsrfToken(current.csrfToken);
          setMe(current);
          setStatus('authed');
        }
      })
      .catch(() =>
      {
        if (active)
        {
          setStatus('anonymous');
        }
      });

    return () =>
    {
      active = false;
    };
  }, []);

  // Live score updates for the header.
  useEffect(() =>
  {
    if (status !== 'authed')
    {
      return undefined;
    }

    return openEventStream('/api/v1/events', { score: () => void refresh().catch(() => undefined) }, (connected) =>
    {
      if (connected)
      {
        refresh().catch(() => undefined);
      }
    });
  }, [status, refresh]);

  const logIn = useCallback(async (
    email: string,
    password: string,
  ) =>
  {
    const current = await unwrap(api.client.POST('/auth/login', { body: { email, password } }));

    api.setCsrfToken(current.csrfToken);
    setMe(current);
    setStatus('authed');
  }, []);

  const logOut = useCallback(async () =>
  {
    await api.client.POST('/auth/logout');
    api.setCsrfToken('');
    setMe(null);
    setStatus('anonymous');
  }, []);

  const value = useMemo(() => ({ status, me, refresh, logIn, logOut }), [status, me, refresh, logIn, logOut]);

  return <SessionContext.Provider value={value}>{children}</SessionContext.Provider>;
}

export function useSession(): SessionState
{
  const context = useContext(SessionContext);

  if (!context)
  {
    throw new Error('useSession needs a SessionProvider');
  }

  return context;
}
