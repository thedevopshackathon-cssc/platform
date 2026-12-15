import { useEffect, type RefObject } from 'react';
import { hasHoverPointer } from './motion.ts';

// Lights the border of every [data-glow] child under the cursor. It writes
// --gx and --gy (pixels, relative to each card) and CSS draws the highlight.
export function useGlow(
  containerRef: RefObject<HTMLElement | null>,
  enabled: boolean,
): void
{
  useEffect(
() =>
  {
    const container = containerRef.current;

    if (!enabled || !container || !hasHoverPointer())
    {
      return undefined;
    }

    let frame = 0;

    const onPointerMove = (event: PointerEvent): void =>
    {
      cancelAnimationFrame(frame);

      frame = requestAnimationFrame(() =>
      {
        for (const card of container.querySelectorAll<HTMLElement>('[data-glow]'))
        {
          const bounds = card.getBoundingClientRect();

          card.style.setProperty('--gx', `${event.clientX - bounds.left}px`);
          card.style.setProperty('--gy', `${event.clientY - bounds.top}px`);
        }
      });
    };

    container.addEventListener('pointermove', onPointerMove, { passive: true });

    return () =>
    {
      cancelAnimationFrame(frame);
      container.removeEventListener('pointermove', onPointerMove);
    };
  },
[containerRef, enabled]
);
}
