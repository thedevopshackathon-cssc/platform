import { useEffect, type RefObject } from 'react';
import { hasHoverPointer, prefersReducedMotion } from './motion.ts';

// Gives every [data-portrait] element inside a container a soft circle of light that
// follows the cursor. It writes --mx and --my (pixels, relative to each element) and CSS
// uses them to reveal the element only where the light falls. The light eases toward the
// cursor. With no mouse (touch screens) nothing is revealed at all.
export function useCursorMask(
  containerRef: RefObject<HTMLElement | null>,
  enabled: boolean,
): void
{
  useEffect(() =>
  {
    const container = containerRef.current;

    if (!enabled || !container || !hasHoverPointer())
    {
      return undefined;
    }

    const reduced = prefersReducedMotion();
    let targetX = -9999;
    let targetY = -9999;
    let currentX = -9999;
    let currentY = -9999;
    let frame = 0;
    let visible = true;
    let writtenX = -99999;
    let writtenY = -99999;

    const apply = (): void =>
    {
      // Skip the work when the light has barely moved since the last write.
      if (Math.abs(currentX - writtenX) < 0.4 && Math.abs(currentY - writtenY) < 0.4)
      {
        return;
      }

      writtenX = currentX;
      writtenY = currentY;

      for (const element of container.querySelectorAll<HTMLElement>('[data-portrait]'))
      {
        const bounds = element.getBoundingClientRect();

        element.style.setProperty('--mx', `${(currentX - bounds.left).toFixed(1)}px`);
        element.style.setProperty('--my', `${(currentY - bounds.top).toFixed(1)}px`);
      }
    };

    const onPointerMove = (event: PointerEvent): void =>
    {
      if (event.pointerType === 'touch')
      {
        return;
      }

      // The first move jumps to the cursor instead of sliding in from off screen.
      if (currentX < -9000)
      {
        currentX = event.clientX;
        currentY = event.clientY;
      }

      targetX = event.clientX;
      targetY = event.clientY;

      if (reduced)
      {
        currentX = targetX;
        currentY = targetY;
        apply();
      }
    };

    const onPointerLeave = (): void =>
    {
      targetX = -9999;
      targetY = -9999;
      currentX = -9999;
      currentY = -9999;
      apply();
    };

    const tick = (): void =>
    {
      if (visible && targetX > -9000)
      {
        currentX += (targetX - currentX) * 0.14;
        currentY += (targetY - currentY) * 0.14;
        apply();
      }

      frame = requestAnimationFrame(tick);
    };

    const observer = new IntersectionObserver((entries) =>
    {
      visible = entries.some((entry) => entry.isIntersecting);
    });

    observer.observe(container);
    window.addEventListener('pointermove', onPointerMove, { passive: true });
    document.documentElement.addEventListener('pointerleave', onPointerLeave);

    if (!reduced)
    {
      frame = requestAnimationFrame(tick);
    }

    return () =>
    {
      cancelAnimationFrame(frame);
      observer.disconnect();
      window.removeEventListener('pointermove', onPointerMove);
      document.documentElement.removeEventListener('pointerleave', onPointerLeave);
    };
  }, [containerRef, enabled]);
}
