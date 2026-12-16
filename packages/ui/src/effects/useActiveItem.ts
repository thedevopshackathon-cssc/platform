import { useEffect, type RefObject } from 'react';
import { hasHoverPointer } from './motion.ts';

// Marks one child of a container with data-active="true" so CSS can highlight it.
//   - With a mouse or trackpad, the item under the cursor is the active one. It follows
//     the cursor, and also updates when the page scrolls under a resting cursor.
//   - On touch screens there is no cursor, so the item crossing the middle of the
//     screen is the active one instead.
// The last active item stays lit until another takes over. Without JavaScript nothing
// is marked, and the styles that dim the others only apply once this hook has run
// (the container gets data-ready).
export function useActiveItem(
  containerRef: RefObject<HTMLElement | null>,
  itemSelector: string,
): void
{
  useEffect(() =>
  {
    const container = containerRef.current;

    if (!container)
    {
      return undefined;
    }

    const items = [...container.querySelectorAll<HTMLElement>(itemSelector)];

    const activate = (target: HTMLElement): void =>
    {
      for (const item of items)
      {
        item.dataset.active = item === target ? 'true' : 'false';
      }
    };

    container.dataset.ready = 'true';

    // Start with the first item lit, so the list never looks empty.
    if (items[0])
    {
      activate(items[0]);
    }

    // ----- Touch screens: follow the middle of the screen. -----
    if (!hasHoverPointer())
    {
      const observer = new IntersectionObserver(
        (entries) =>
        {
          for (const entry of entries)
          {
            if (entry.isIntersecting)
            {
              activate(entry.target as HTMLElement);
            }
          }
        },
        { rootMargin: '-46% 0px -46% 0px', threshold: 0 },
      );

      for (const item of items)
      {
        observer.observe(item);
      }

      return () =>
      {
        observer.disconnect();
        delete container.dataset.ready;
      };
    }

    // ----- Mouse: follow the cursor. -----
    let pointerX = -1;
    let pointerY = -1;
    let frame = 0;

    // The item whose vertical centre is nearest the cursor wins, so the gaps between
    // cards never leave the list with nothing lit.
    const pick = (): void =>
    {
      const bounds = container.getBoundingClientRect();

      if (pointerX < bounds.left || pointerX > bounds.right || pointerY < bounds.top || pointerY > bounds.bottom)
      {
        return;
      }

      let nearest: HTMLElement | null = null;
      let nearestDistance = Infinity;

      for (const item of items)
      {
        const rect = item.getBoundingClientRect();
        const distance = Math.abs(pointerY - (rect.top + rect.height / 2));

        if (distance < nearestDistance)
        {
          nearest = item;
          nearestDistance = distance;
        }
      }

      if (nearest)
      {
        activate(nearest);
      }
    };

    const schedule = (): void =>
    {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(pick);
    };

    const onPointerMove = (event: PointerEvent): void =>
    {
      pointerX = event.clientX;
      pointerY = event.clientY;
      schedule();
    };

    window.addEventListener('pointermove', onPointerMove, { passive: true });
    window.addEventListener('scroll', schedule, { passive: true });

    return () =>
    {
      cancelAnimationFrame(frame);
      window.removeEventListener('pointermove', onPointerMove);
      window.removeEventListener('scroll', schedule);
      delete container.dataset.ready;
    };
  }, [containerRef, itemSelector]);
}
