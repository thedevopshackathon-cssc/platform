import { useEffect, useRef, useState } from 'react';
import { prefersReducedMotion } from './motion.ts';
import './particle-text.css';

type ParticleTextProps = {
  text: string;
  enabled: boolean;
  // Selector of an ancestor that should receive pointer events (default: this element).
  hostSelector?: string;
};

const maxParticles = 2600;
// The fly-in always takes about this long, however slow the computer is.
const introDuration = 1100;
// When nothing is happening the words only shimmer, so they redraw at about 24 frames a second.
const idleFrameGap = 42;
const pointerRadius = 150;
const springStrength = 0.045;
const damping = 0.87;

function hexToRgb(hex: string): [number, number, number]
{
  const clean = hex.replace('#', '');

  return [
    parseInt(clean.slice(0, 2), 16),
    parseInt(clean.slice(2, 4), 16),
    parseInt(clean.slice(4, 6), 16),
  ];
}

// Draws text as a swarm of particles.
//   - On load the swarm flies in from the dark and assembles into the words, sweeping left to right.
//   - At rest every particle breathes a little, so the words shimmer.
//   - The cursor pushes particles away and swirls them; a click or tap throws them outward.
//   - Brighter "spark" particles of varied size sit among the accent-coloured ones for depth.
// The real text always stays in the document (visible without JavaScript, read by screen
// readers); the canvas is decoration that takes over visually once it is ready.
export function ParticleText({ text, enabled, hostSelector }: ParticleTextProps)
{
  const wrapRef = useRef<HTMLDivElement>(null);
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const [ready, setReady] = useState(false);

  useEffect(() =>
  {
    const wrap = wrapRef.current;
    const canvas = canvasRef.current;
    const context = canvas?.getContext('2d');

    if (!enabled || !wrap || !canvas || !context)
    {
      return undefined;
    }

    const reduced = prefersReducedMotion();
    const host = (hostSelector ? wrap.closest<HTMLElement>(hostSelector) : null) ?? wrap;
    const accentColor = hexToRgb(getComputedStyle(wrap).getPropertyValue('--color-accent').trim() || '#FCC900');
    const pointer = { x: -9999, y: -9999, active: false };
    let positionsX = new Float32Array(0);
    let positionsY = new Float32Array(0);
    let velocitiesX = new Float32Array(0);
    let velocitiesY = new Float32Array(0);
    let homesX = new Float32Array(0);
    let homesY = new Float32Array(0);
    let sizes = new Float32Array(0);
    let phases = new Float32Array(0);
    let delays = new Float32Array(0);
    let sparks = new Uint8Array(0);
    let landed = new Uint8Array(0);
    let dpr = 1;
    let frame = 0;
    let cancelled = false;
    let visible = true;
    let resizeTimer = 0;
    let startTime = 0;
    let lastFrameTime = 0;
    let lastDrawTime = 0;
    let busyUntil = 0;

    const draw = (time: number): void =>
    {
      context.setTransform(dpr, 0, 0, dpr, 0, 0);
      context.clearRect(0, 0, canvas.width, canvas.height);

      const shimmer = reduced ? 0 : 0.7;
      const clock = time / 900;
      const bodyPath = new Path2D();
      const sparkPath = new Path2D();

      // One pass over the particles: the accent-coloured body of the words, and bright sparks.
      for (let idx = 0; idx < positionsX.length; idx += 1)
      {
        const wobbleX = Math.sin(clock + phases[idx]!) * shimmer;
        const wobbleY = Math.cos(clock * 1.3 + phases[idx]!) * shimmer;
        const size = sizes[idx]!;

        (sparks[idx] === 1 ? sparkPath : bodyPath).rect(positionsX[idx]! + wobbleX, positionsY[idx]! + wobbleY, size, size);
      }

      context.fillStyle = `rgb(${accentColor[0]}, ${accentColor[1]}, ${accentColor[2]})`;
      context.fill(bodyPath);
      context.fillStyle = 'rgb(255, 244, 200)';
      context.fill(sparkPath);
    };

    // Step the physics. Everything is scaled by the real time since the last frame, so a slow
    // computer gets the same motion in fewer, bigger steps instead of slow motion.
    const step = (
      time: number,
      frames: number,
      introFrames: number,
    ): void =>
    {
      const elapsed = time - startTime;
      // The fly-in uses the real elapsed time, with no cap, so it always finishes on schedule.
      const introEase = 1 - Math.exp(-introFrames * 0.13);
      const dampingStep = damping ** frames;

      for (let idx = 0; idx < positionsX.length; idx += 1)
      {
        const sinceStart = elapsed - delays[idx]!;

        // Particles wait for their turn in the opening sweep.
        if (sinceStart < 0)
        {
          continue;
        }

        // Fly-in: glide straight to the home spot. It always finishes on time.
        if (sinceStart < introDuration)
        {
          landed[idx] = 0;
          positionsX[idx] = positionsX[idx]! + (homesX[idx]! - positionsX[idx]!) * introEase;
          positionsY[idx] = positionsY[idx]! + (homesY[idx]! - positionsY[idx]!) * introEase;
          velocitiesX[idx] = 0;
          velocitiesY[idx] = 0;

          continue;
        }

        // The moment the fly-in is over, put the particle exactly at home, whatever the frame rate was.
        if (landed[idx] === 0)
        {
          landed[idx] = 1;
          positionsX[idx] = homesX[idx]!;
          positionsY[idx] = homesY[idx]!;
          velocitiesX[idx] = 0;
          velocitiesY[idx] = 0;

          continue;
        }

        let velocityX = velocitiesX[idx]!;
        let velocityY = velocitiesY[idx]!;
        const positionX = positionsX[idx]!;
        const positionY = positionsY[idx]!;

        if (pointer.active)
        {
          const deltaX = positionX - pointer.x;
          const deltaY = positionY - pointer.y;
          const distance = Math.hypot(deltaX, deltaY);

          if (distance < pointerRadius && distance > 0.001)
          {
            const strength = (1 - distance / pointerRadius) ** 2;
            const push = strength * 5.5 * frames;
            const swirl = strength * 2.2 * frames;

            velocityX += (deltaX / distance) * push - (deltaY / distance) * swirl;
            velocityY += (deltaY / distance) * push + (deltaX / distance) * swirl;
          }
        }

        velocityX += (homesX[idx]! - positionX) * springStrength * frames;
        velocityY += (homesY[idx]! - positionY) * springStrength * frames;
        velocityX *= dampingStep;
        velocityY *= dampingStep;

        velocitiesX[idx] = velocityX;
        velocitiesY[idx] = velocityY;
        positionsX[idx] = positionX + velocityX * frames;
        positionsY[idx] = positionY + velocityY * frames;
      }
    };

    const tick = (time: number): void =>
    {
      frame = requestAnimationFrame(tick);

      if (!visible || document.hidden)
      {
        lastFrameTime = time;

        return;
      }

      // Fast frames while something moves (the fly-in, the cursor, a burst); relaxed when idle.
      const busy = time - startTime < introDuration + 1400 || pointer.active || time < busyUntil;

      if (!busy && time - lastDrawTime < idleFrameGap)
      {
        return;
      }

      const rawFrames = Math.max(0.5, (time - lastFrameTime) / 16.67);
      const frames = Math.min(4, rawFrames);

      lastFrameTime = time;
      lastDrawTime = time;
      step(time, frames, Math.min(90, rawFrames));
      draw(time);
    };

    // Render the text to a hidden canvas and make a particle for every filled sample.
    const build = async (): Promise<void> =>
    {
      const fontStack = getComputedStyle(wrap).getPropertyValue('--font-wide').trim() || 'sans-serif';

      await document.fonts.load(`800 64px ${fontStack}`).catch(() => []);

      if (cancelled)
      {
        return;
      }

      dpr = Math.min(window.devicePixelRatio || 1, 2);

      const width = wrap.clientWidth;
      const height = wrap.clientHeight;

      canvas.width = Math.round(width * dpr);
      canvas.height = Math.round(height * dpr);

      const sampleCanvas = document.createElement('canvas');
      const sampleContext = sampleCanvas.getContext('2d', { willReadFrequently: true });

      sampleCanvas.width = width;
      sampleCanvas.height = height;

      if (!sampleContext)
      {
        return;
      }

      // Fit the text to the available width and height.
      let fontSize = height * 0.86;

      sampleContext.font = `800 ${fontSize}px ${fontStack}`;
      sampleContext.fontStretch = 'expanded';

      const measuredWidth = sampleContext.measureText(text).width;

      if (measuredWidth > width * 0.98)
      {
        fontSize *= (width * 0.98) / measuredWidth;
        sampleContext.font = `800 ${fontSize}px ${fontStack}`;
        sampleContext.fontStretch = 'expanded';
      }

      sampleContext.textBaseline = 'middle';
      sampleContext.textAlign = 'center';
      sampleContext.fillStyle = '#000';
      sampleContext.fillText(text, width / 2, height / 2);

      const pixels = sampleContext.getImageData(0, 0, width, height).data;

      // Sample on a fine grid. Widen the grid until the particle count is affordable.
      let gridStep = Math.max(2, Math.round(width / 260));
      let points: number[];

      for (;;)
      {
        points = [];

        for (let rowY = 0; rowY < height; rowY += gridStep)
        {
          for (let columnX = 0; columnX < width; columnX += gridStep)
          {
            if (pixels[(rowY * width + columnX) * 4 + 3]! > 128)
            {
              points.push(columnX, rowY);
            }
          }
        }

        if (points.length / 2 <= maxParticles)
        {
          break;
        }

        gridStep += 1;
      }

      const count = points.length / 2;

      homesX = new Float32Array(count);
      homesY = new Float32Array(count);
      positionsX = new Float32Array(count);
      positionsY = new Float32Array(count);
      velocitiesX = new Float32Array(count);
      velocitiesY = new Float32Array(count);
      sizes = new Float32Array(count);
      phases = new Float32Array(count);
      delays = new Float32Array(count);
      sparks = new Uint8Array(count);
      landed = new Uint8Array(count);

      for (let idx = 0; idx < count; idx += 1)
      {
        const homeX = points[idx * 2]!;
        const homeY = points[idx * 2 + 1]!;
        const isSpark = Math.random() < 0.14;

        homesX[idx] = homeX;
        homesY[idx] = homeY;
        phases[idx] = Math.random() * Math.PI * 2;
        sparks[idx] = isSpark ? 1 : 0;
        sizes[idx] = isSpark ? gridStep * (1 + Math.random() * 0.9) : gridStep * (0.7 + Math.random() * 0.45);

        if (reduced)
        {
          positionsX[idx] = homeX;
          positionsY[idx] = homeY;
        }
        else
        {
          // Start scattered in the dark and fly in, sweeping from left to right.
          positionsX[idx] = homeX + (Math.random() - 0.5) * width * 0.9;
          positionsY[idx] = homeY + (Math.random() - 0.2) * height * 5 + height;
          delays[idx] = (homeX / width) * 900 + Math.random() * 250;
        }
      }

      startTime = performance.now();
      lastFrameTime = startTime;
      draw(startTime);
      setReady(true);
    };

    const onPointerMove = (event: PointerEvent): void =>
    {
      const bounds = canvas.getBoundingClientRect();

      pointer.x = event.clientX - bounds.left;
      pointer.y = event.clientY - bounds.top;
      pointer.active = true;
      busyUntil = performance.now() + 1500;
    };

    const onPointerLeave = (): void =>
    {
      pointer.active = false;
      busyUntil = performance.now() + 1500;
    };

    // A tap or click throws the particles outward in a burst.
    const onPointerDown = (event: PointerEvent): void =>
    {
      const bounds = canvas.getBoundingClientRect();
      const originX = event.clientX - bounds.left;
      const originY = event.clientY - bounds.top;

      for (let idx = 0; idx < positionsX.length; idx += 1)
      {
        const deltaX = positionsX[idx]! - originX;
        const deltaY = positionsY[idx]! - originY;
        const distance = Math.max(Math.hypot(deltaX, deltaY), 1);
        const force = Math.max(0, 1 - distance / 260) * 20;

        velocitiesX[idx] = velocitiesX[idx]! + (deltaX / distance) * force;
        velocitiesY[idx] = velocitiesY[idx]! + (deltaY / distance) * force;
      }

      busyUntil = performance.now() + 2000;
    };

    const onResize = (): void =>
    {
      window.clearTimeout(resizeTimer);
      resizeTimer = window.setTimeout(() => void build(), 150);
    };

    const resizeObserver = new ResizeObserver(onResize);

    // Pause the loop while the words are off screen.
    const visibilityObserver = new IntersectionObserver((entries) =>
    {
      visible = entries.some((entry) => entry.isIntersecting);
    });

    void build();
    resizeObserver.observe(wrap);
    visibilityObserver.observe(wrap);

    if (!reduced)
    {
      frame = requestAnimationFrame(tick);
      host.addEventListener('pointermove', onPointerMove, { passive: true });
      host.addEventListener('pointerleave', onPointerLeave);
      host.addEventListener('pointerdown', onPointerDown, { passive: true });
    }

    return () =>
    {
      cancelled = true;
      cancelAnimationFrame(frame);
      window.clearTimeout(resizeTimer);
      resizeObserver.disconnect();
      visibilityObserver.disconnect();
      host.removeEventListener('pointermove', onPointerMove);
      host.removeEventListener('pointerleave', onPointerLeave);
      host.removeEventListener('pointerdown', onPointerDown);
    };
  }, [enabled, text, hostSelector]);

  return (
    <div ref={wrapRef} className="particle-text" data-ready={ready}>
      <p className="particle-text__fallback">{text}</p>
      <canvas ref={canvasRef} className="particle-text__canvas" aria-hidden="true" />
    </div>
  );
}
