import { useEffect } from 'react';
import type { SiteData } from '@hackathon/theme';
import './splash.css';

type SplashProps = {
  copy: SiteData['theme']['copy']['splash'];
  emblemSrc: string;
  enabled: boolean;
};

// A short "lab is provisioning" screen, shown once per browser session.
// The <html> element carries the "splash-on" class from an inline script that runs
// before first paint, so there is no flash of the page underneath. Visitors who
// ask for reduced motion never get it, and a pure CSS timer hides it if the
// script never runs.
export function Splash({ copy, emblemSrc, enabled }: SplashProps)
{
  useEffect(
() =>
  {
    const root = document.documentElement;

    if (!enabled || !root.classList.contains('splash-on'))
    {
      return undefined;
    }

    const fadeTimer = window.setTimeout(
() =>
    {
      root.classList.add('splash-done');

      try
      {
        sessionStorage.setItem('splash-seen', '1');
      }
      catch
      {
        // Storage can be blocked. The splash then shows again next visit, which is harmless.
      }
    },
1300
);

    const removeTimer = window.setTimeout(
() =>
    {
      root.classList.remove('splash-on', 'splash-done');
    },
1800
);

    return () =>
    {
      window.clearTimeout(fadeTimer);
      window.clearTimeout(removeTimer);
    };
  },
[enabled]
);

  if (!enabled)
  {
    return null;
  }

  return (
    <div className="splash" aria-hidden="true">
      <div className="splash__inner">
        <div className="splash__ring">
          <svg viewBox="0 0 100 100" className="splash__svg">
            <circle cx="50" cy="50" r="48" className="splash__track" />
            <circle cx="50" cy="50" r="48" pathLength="100" className="splash__progress" />
          </svg>
          <div className="splash__ring-text">
            <img src={emblemSrc} alt="" className="splash__mark" height="40" />
            <p className="splash__status">{copy.status}</p>
            <p className="splash__loading">{copy.loading}</p>
          </div>
        </div>
        <blockquote className="splash__quote">{copy.quote}</blockquote>
      </div>
    </div>
  );
}
