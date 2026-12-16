import { useEffect, useRef } from 'react';
import { prefersReducedMotion } from './motion.ts';
import './reveal-mesh.css';

type RevealMeshProps = {
  // Address of the theme's mesh tile (an SVG whose shapes become the pattern).
  src: string;
  // Radius of the light in pixels.
  radius: number;
};

// Things the art must never touch. Text is measured line by line (so a short heading
// only blocks its own words), boxes are measured whole.
const textSelector = 'h1, h2, h3, h4, p, li, time, summary, label, dt, dd, blockquote';
const boxSelector = 'img, canvas:not(.reveal-mesh), button, .btn, .card, header, footer, details, .timeline__card, .prizes__card, .partners__slot, .marquee, pre';
const keepOutPadding = 10;

function hexToRgb(hex: string): [number, number, number]
{
  const clean = hex.replace('#', '');

  return [
    parseInt(clean.slice(0, 2), 16),
    parseInt(clean.slice(2, 4), 16),
    parseInt(clean.slice(4, 6), 16),
  ];
}

// A hidden pattern of small drawings behind the whole page. A soft circle follows the
// cursor and shows the drawings, but only on empty background: anywhere there is text,
// a card, a button or an image, the art is cut away, so it never competes with
// anything readable. On touch screens (no cursor) the light drifts slowly.
// Drawing happens on one canvas; moving the cursor never re-renders React.
export function RevealMesh({ src, radius }: RevealMeshProps)
{
  const canvasRef = useRef<HTMLCanvasElement>(null);

  useEffect(() =>
  {
    const canvas = canvasRef.current;
    const context = canvas?.getContext('2d');

    if (!canvas || !context)
    {
      return undefined;
    }

    const reduced = prefersReducedMotion();
    const accent = hexToRgb(getComputedStyle(document.documentElement).getPropertyValue('--color-accent').trim() || '#FCC900');
    const tile = new Image();
    let pattern: CanvasPattern | null = null;
    let dpr = 1;
    let targetX = -9999;
    let targetY = -9999;
    let currentX = -9999;
    let currentY = -9999;
    let lastPointerTime = -Infinity;
    let frame = 0;
    // Everything readable on the page, as rectangles in PAGE coordinates. Measuring the page is the
    // expensive part, so it is done at most about once a second; between measurements the saved
    // rectangles are shifted by the current scroll position.
    let keepOut: { left: number; top: number; right: number; bottom: number }[] = [];
    let measuredAt = -Infinity;
    let lastDrawTime = 0;
    let cancelled = false;

    const resize = (): void =>
    {
      measuredAt = -Infinity;
      dpr = Math.min(window.devicePixelRatio || 1, 2);
      canvas.width = Math.round(window.innerWidth * dpr);
      canvas.height = Math.round(window.innerHeight * dpr);
    };

    const measure = (time: number): void =>
    {
      if (time - measuredAt < 1200)
      {
        return;
      }

      measuredAt = time;
      keepOut = [];

      const scrollX = window.scrollX;
      const scrollY = window.scrollY;
      const add = (rect: DOMRect): void =>
      {
        if (rect.width > 0 && rect.height > 0)
        {
          keepOut.push({
            left: rect.left + scrollX - keepOutPadding,
            top: rect.top + scrollY - keepOutPadding,
            right: rect.right + scrollX + keepOutPadding,
            bottom: rect.bottom + scrollY + keepOutPadding,
          });
        }
      };

      for (const element of document.querySelectorAll(boxSelector))
      {
        add(element.getBoundingClientRect());
      }

      const range = document.createRange();

      for (const element of document.querySelectorAll(textSelector))
      {
        range.selectNodeContents(element);

        for (const lineRect of range.getClientRects())
        {
          add(lineRect);
        }
      }
    };

    const draw = (time: number): void =>
    {
      context.setTransform(dpr, 0, 0, dpr, 0, 0);
      context.clearRect(0, 0, window.innerWidth, window.innerHeight);

      if (!pattern || currentX < -9000)
      {
        return;
      }

      measure(time);

      const left = currentX - radius;
      const top = currentY - radius;
      const size = radius * 2;

      context.save();
      context.beginPath();
      context.rect(left, top, size, size);
      context.clip();

      // Step 1: the drawings, tiled across the light's square.
      context.globalCompositeOperation = 'source-over';
      context.fillStyle = pattern;
      context.fillRect(left, top, size, size);

      // Step 2: keep only where the light falls, painted in the accent colour.
      const gradient = context.createRadialGradient(currentX, currentY, 0, currentX, currentY, radius);

      gradient.addColorStop(0, `rgba(${accent[0]}, ${accent[1]}, ${accent[2]}, 0.5)`);
      gradient.addColorStop(0.5, `rgba(${accent[0]}, ${accent[1]}, ${accent[2]}, 0.2)`);
      gradient.addColorStop(1, `rgba(${accent[0]}, ${accent[1]}, ${accent[2]}, 0)`);
      context.globalCompositeOperation = 'source-in';
      context.fillStyle = gradient;
      context.fillRect(left, top, size, size);

      // Step 3: cut away everything readable that the light overlaps.
      context.globalCompositeOperation = 'destination-out';
      context.fillStyle = '#000';

      const shiftX = window.scrollX;
      const shiftY = window.scrollY;

      for (const rect of keepOut)
      {
        const rectLeft = rect.left - shiftX;
        const rectTop = rect.top - shiftY;
        const rectRight = rect.right - shiftX;
        const rectBottom = rect.bottom - shiftY;

        if (rectRight > left && rectLeft < left + size && rectBottom > top && rectTop < top + size)
        {
          context.fillRect(rectLeft, rectTop, rectRight - rectLeft, rectBottom - rectTop);
        }
      }

      context.restore();
    };

    const onPointerMove = (event: PointerEvent): void =>
    {
      // A finger is covered by the content it touches; only a mouse or pen drives the light.
      if (event.pointerType === 'touch')
      {
        return;
      }

      // The first move jumps to the pointer instead of sliding in from off screen.
      if (currentX < -9000)
      {
        currentX = event.clientX;
        currentY = event.clientY;
      }

      targetX = event.clientX;
      targetY = event.clientY;
      lastPointerTime = performance.now();

      if (reduced)
      {
        currentX = targetX;
        currentY = targetY;
        draw(performance.now());
      }
    };

    const onPointerLeave = (): void =>
    {
      targetX = -9999;
      targetY = -9999;
      currentX = -9999;
      currentY = -9999;
      lastPointerTime = -Infinity;
      draw(performance.now());
    };

    const tick = (time: number): void =>
    {
      frame = requestAnimationFrame(tick);

      // About 30 frames a second is plenty for a soft light, and nothing runs in a background tab.
      if (document.hidden || time - lastDrawTime < 30)
      {
        return;
      }

      lastDrawTime = time;

      const hasPointer = targetX > -9000;

      // With no mouse (or none for a while) the light wanders slowly on its own.
      if (!hasPointer && time - lastPointerTime > 3500)
      {
        currentX = window.innerWidth * (0.5 + 0.38 * Math.sin(time / 7000));
        currentY = window.innerHeight * (0.5 + 0.3 * Math.sin(time / 5200 + 1));
      }
      else
      {
        currentX += (targetX - currentX) * 0.045;
        currentY += (targetY - currentY) * 0.045;
      }

      draw(time);
    };

    const start = (): void =>
    {
      if (cancelled)
      {
        return;
      }

      pattern = context.createPattern(tile, 'repeat');
      resize();

      if (!reduced)
      {
        frame = requestAnimationFrame(tick);
      }
    };

    tile.onload = start;
    tile.src = src;

    window.addEventListener('resize', resize);
    window.addEventListener('pointermove', onPointerMove, { passive: true });
    document.documentElement.addEventListener('pointerleave', onPointerLeave);

    // With reduced motion there is no loop, so redraw when the page scrolls under a resting cursor.
    const onScroll = (): void =>
    {
      if (reduced)
      {
        draw(performance.now());
      }
    };

    window.addEventListener('scroll', onScroll, { passive: true });

    return () =>
    {
      cancelled = true;
      cancelAnimationFrame(frame);
      window.removeEventListener('resize', resize);
      window.removeEventListener('pointermove', onPointerMove);
      window.removeEventListener('scroll', onScroll);
      document.documentElement.removeEventListener('pointerleave', onPointerLeave);
    };
  }, [src, radius]);

  return <canvas ref={canvasRef} className="reveal-mesh" aria-hidden="true" />;
}
