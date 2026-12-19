import { useEffect, useState } from 'react';
import { unwrap } from '@hackathon/api-client';
import { openEventStream } from '@hackathon/app-kit';
import { api } from './api.ts';

type Item = { id: string; body: string };

const dismissedKey = 'hk_dismissed_announcement';

// The newest message from the organisers, shown under the header until the team closes it. New ones arrive by themselves.
export function Announcements()
{
  const [latest, setLatest] = useState<Item | null>(null);
  const [dismissed, setDismissed] = useState(() => window.localStorage.getItem(dismissedKey) ?? '');

  useEffect(() =>
  {
    let active = true;

    const load = () =>
    {
      unwrap(api.client.GET('/announcements'))
        .then((list) =>
        {
          if (active && list.length > 0 && list[0])
          {
            setLatest({ id: list[0].id, body: list[0].body });
          }
        })
        .catch(() => undefined);
    };
    const stop = openEventStream('/api/v1/events', { announcement: (data) => setLatest(data as Item) }, (connected) =>
    {
      if (connected)
      {
        load();
      }
    });

    return () =>
    {
      active = false;
      stop();
    };
  }, []);

  if (!latest || latest.id === dismissed)
  {
    return null;
  }

  return (
    <div className="portal-announcement" role="status">
      <p>{latest.body}</p>
      <button
        type="button"
        onClick={() =>
        {
          window.localStorage.setItem(dismissedKey, latest.id);
          setDismissed(latest.id);
        }}
      >
        Close
      </button>
    </div>
  );
}
