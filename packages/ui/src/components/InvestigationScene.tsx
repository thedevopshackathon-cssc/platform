import { useId } from 'react';
import './investigation-scene.css';

type InvestigationSceneProps = {
  title: string;
  body?: string;
  // The small line under the picture, with three dots that keep blinking, for example "The GCPD is on it".
  status?: string;
};

// What the apps show while there is nothing to show yet: a case board in a dark room. A lamp sways over it, red string is pulled
// between the cards, a magnifying glass keeps looking and a mug steams on the desk. Colours come from the theme variables and
// every part keeps still for people who ask for less motion.
export function InvestigationScene({ title, body, status }: InvestigationSceneProps)
{
  const id = useId().replace(/:/g, '');

  return (
    <div className="scene" role="status">
      <svg className="scene__art" viewBox="0 0 420 270" aria-hidden="true" focusable="false">
        <defs>
          <linearGradient id={`${id}-beam`} x1="0" y1="0" x2="0" y2="1" gradientUnits="objectBoundingBox">
            <stop offset="0" stopColor="var(--color-accent)" stopOpacity="0.32" />
            <stop offset="1" stopColor="var(--color-accent)" stopOpacity="0" />
          </linearGradient>
          <pattern id={`${id}-tape`} width="22" height="22" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
            <rect width="11" height="22" fill="var(--color-accent)" />
            <rect x="11" width="11" height="22" fill="#14161c" />
          </pattern>
        </defs>

        <g className="scene__beam">
          <polygon points="210,-60 70,214 350,214" fill={`url(#${id}-beam)`} />
        </g>

        <rect x="52" y="34" width="316" height="176" rx="12" className="scene__board" />

        <g className="scene__card scene__card--one">
          <rect x="78" y="62" width="84" height="62" rx="5" className="scene__paper" />
          <circle cx="120" cy="86" r="11" className="scene__ink" />
          <path d="M98 114c2-12 10-16 22-16s20 4 22 16" className="scene__ink" />
        </g>
        <g className="scene__card scene__card--two">
          <rect x="190" y="54" width="86" height="66" rx="5" className="scene__paper" />
          <path d="M204 76h58M204 88h46M204 100h54" className="scene__ink" />
        </g>
        <g className="scene__card scene__card--three">
          <rect x="296" y="70" width="52" height="58" rx="5" className="scene__paper" />
          <path d="M306 86h32M306 98h24M306 110h30" className="scene__ink" />
        </g>
        <g className="scene__card scene__card--four">
          <rect x="132" y="140" width="76" height="52" rx="5" className="scene__unknown" />
          <text x="170" y="175" textAnchor="middle" className="scene__question">
            ?
          </text>
        </g>

        <path className="scene__string" pathLength={1} d="M120 62 C150 30 200 30 233 54 S 320 50 322 70 S 200 120 170 140" />

        <circle cx="120" cy="62" r="4.5" className="scene__pin" />
        <circle cx="233" cy="54" r="4.5" className="scene__pin scene__pin--b" />
        <circle cx="322" cy="70" r="4.5" className="scene__pin scene__pin--c" />
        <circle cx="170" cy="140" r="4.5" className="scene__pin scene__pin--d" />

        <g className="scene__glass">
          <circle cx="0" cy="0" r="17" className="scene__lens" />
          <path d="M12 12L30 30" className="scene__handle" />
        </g>

        <rect x="52" y="196" width="316" height="14" className="scene__tape" fill={`url(#${id}-tape)`} />

        <path d="M20 236H400" className="scene__desk" />

        <g className="scene__mug">
          <path d="M318 214h34v18a8 8 0 0 1-8 8h-18a8 8 0 0 1-8-8z" className="scene__paper" />
          <path d="M352 220h6a6 6 0 0 1 0 12h-6" className="scene__ink" />
          <path className="scene__steam scene__steam--one" d="M328 206c-5-6 5-10 0-18" />
          <path className="scene__steam scene__steam--two" d="M338 206c-5-6 5-10 0-18" />
          <path className="scene__steam scene__steam--three" d="M348 206c-5-6 5-10 0-18" />
        </g>
      </svg>

      <h2 className="scene__title">{title}</h2>
      {body ? <p className="scene__body">{body}</p> : null}
      {status ? (
        <p className="scene__status">
          {status}
          <span className="scene__dots" aria-hidden="true">
            <i />
            <i />
            <i />
          </span>
        </p>
      ) : null}
    </div>
  );
}
