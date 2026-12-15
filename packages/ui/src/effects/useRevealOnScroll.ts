import { useEffect } from 'react';

// Adds the class "is-in" to every [data-reveal] element the first time it scrolls
// into view. CSS does the actual fade. Without JavaScript the elements are never
// hidden in the first place (the hiding rule needs the "js" class on <html>).
export function useRevealOnScroll(enabled: boolean): void
{
  useEffect(
() =>
  {
    if (!enabled)
    {
      return undefined;
    }

    const observer = new IntersectionObserver(
      (entries) =>
      {
        for (const entry of entries)
        {
          // Reveal what is on screen, and also what a fast scroll or anchor jump went past.
          if (entry.isIntersecting || entry.boundingClientRect.top < 0)
          {
            entry.target.classList.add('is-in');
            observer.unobserve(entry.target);
          }
        }
      },
      { threshold: 0.12, rootMargin: '0px 0px -6% 0px' },
    );

    for (const element of document.querySelectorAll('[data-reveal]'))
    {
      observer.observe(element);
    }

    return () => observer.disconnect();
  },
[enabled]
);
}
