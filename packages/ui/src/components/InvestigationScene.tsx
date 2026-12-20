import { useId } from 'react';
import './investigation-scene.css';

type InvestigationSceneProps = {
  // One short line under the picture. Three dots after it keep blinking.
  title: string;
  // A smaller picture for a tile in a list, one for every challenge that is not open yet.
  compact?: boolean;
};

// What the apps show while there is nothing to show yet: a case board in a dark room. A lamp sways over it, red string is pulled
// between the cards, and the mascot, a detective owl with a magnifying glass, studies the card nobody has filled in yet. Colours come from the theme variables and
// every part keeps still for people who ask for less motion.
export function InvestigationScene({ title, compact = false }: InvestigationSceneProps)
{
  const id = useId().replace(/:/g, '');

  return (
    <div className={compact ? 'scene scene--compact' : 'scene'} role="status">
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

        <rect x="52" y="196" width="316" height="14" className="scene__tape" fill={`url(#${id}-tape)`} />

        <path d="M20 236H400" className="scene__desk" />

        <g className="scene__owl" transform="translate(98 236) scale(1.35)">
          <path d="M-8 0h-6M-8 0v-4M8 0h6M8 0v-4" className="scene__foot" />
          <ellipse cx="0" cy="-36" rx="25" ry="33" className="scene__paper" />
          <ellipse cx="0" cy="-30" rx="14" ry="21" className="scene__belly" />
          <path d="M-7 -40l3 3 3-3M1 -40l3 3 3-3M-3 -28l3 3 3-3M-7 -18l3 3 3-3M1 -18l3 3 3-3" className="scene__ink scene__feather" />
          <path d="M-25 -46c-10 8-12 22-4 32l10-6z" className="scene__paper" />
          <g className="scene__lens-arm">
            <path d="M24 -44c9 6 11 16 6 22l-9-4z" className="scene__paper" />
            <path d="M28 -30l14 -14" className="scene__handle" />
            <circle cx="50" cy="-52" r="11" className="scene__lens" />
          </g>
          <g className="scene__head">
            <circle cx="0" cy="-76" r="23" className="scene__paper" />
            <g className="scene__eyes">
              <circle cx="-9.5" cy="-78" r="8.5" className="scene__eye" />
              <circle cx="9.5" cy="-78" r="8.5" className="scene__eye" />
              <g className="scene__pupils">
                <circle cx="-9.5" cy="-78" r="3.6" className="scene__pupil" />
                <circle cx="9.5" cy="-78" r="3.6" className="scene__pupil" />
              </g>
            </g>
            <path d="M0 -73l-4.5 6h9z" className="scene__beak" />
            <ellipse cx="0" cy="-95" rx="30" ry="6" className="scene__hat" />
            <path d="M-16 -95c0-12 3-19 16-19s16 7 16 19z" className="scene__hat" />
            <path d="M-16.5 -100h33" className="scene__band" />
          </g>
        </g>

        <g className="scene__mug">
          <path d="M318 214h34v18a8 8 0 0 1-8 8h-18a8 8 0 0 1-8-8z" className="scene__paper" />
          <path d="M352 220h6a6 6 0 0 1 0 12h-6" className="scene__ink" />
          <path className="scene__steam scene__steam--one" d="M328 206c-5-6 5-10 0-18" />
          <path className="scene__steam scene__steam--two" d="M338 206c-5-6 5-10 0-18" />
          <path className="scene__steam scene__steam--three" d="M348 206c-5-6 5-10 0-18" />
        </g>
      </svg>

      <h2 className="scene__title">
        {title}
        <span className="scene__dots" aria-hidden="true">
          <i>.</i>
          <i>.</i>
          <i>.</i>
        </span>
      </h2>
    </div>
  );
}
