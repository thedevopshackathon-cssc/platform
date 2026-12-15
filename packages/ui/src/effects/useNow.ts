import { useEffect, useState } from 'react';

// Current time in milliseconds, ticking once a second. It is null on the server and
// on the first browser render so both produce identical HTML (no hydration mismatch).
export function useNow(): number | null
{
  const [now, setNow] = useState<number | null>(null);

  useEffect(
() =>
  {
    setNow(Date.now());

    const timer = window.setInterval(() => setNow(Date.now()), 1000);

    return () => window.clearInterval(timer);
  },
[]
);

  return now;
}
