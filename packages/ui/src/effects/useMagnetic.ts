import { useEffect, useRef, type RefObject } from 'react';
import { hasHoverPointer, prefersReducedMotion } from './motion.ts';

// Pulls an element a few pixels toward the cursor when the cursor is near it.
// Returns the ref to attach. Does nothing on touch screens or with reduced motion.
export function useMagnetic<ElementType extends HTMLElement>(enabled: boolean): RefObject<ElementType | null>
{
  const elementRef = useRef<ElementType | null>(null);

  useEffect(
() =>
  {
    const element = elementRef.current;

    if (!enabled || !element || prefersReducedMotion() || !hasHoverPointer())
    {
      return undefined;
    }

    let frame = 0;

    const onPointerMove = (event: PointerEvent): void =>
    {
      cancelAnimationFrame(frame);

      frame = requestAnimationFrame(() =>
      {
        const bounds = element.getBoundingClientRect();
        const offsetX = event.clientX - (bounds.left + bounds.width / 2);
        const offsetY = event.clientY - (bounds.top + bounds.height / 2);
        const reach = Math.max(bounds.width, bounds.height) * 0.9;

        element.style.transform = Math.hypot(offsetX, offsetY) < reach
          ? `translate(${(offsetX * 0.22).toFixed(1)}px, ${(offsetY * 0.32).toFixed(1)}px)`
          : '';
      });
    };

    window.addEventListener('pointermove', onPointerMove, { passive: true });

    return () =>
    {
      cancelAnimationFrame(frame);
      window.removeEventListener('pointermove', onPointerMove);
      element.style.transform = '';
    };
  },
[enabled]
);

  return elementRef;
}
