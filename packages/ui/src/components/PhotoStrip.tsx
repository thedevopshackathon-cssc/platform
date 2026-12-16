import { useRef, useState, type CSSProperties, type PointerEvent } from 'react';
import './photo-strip.css';

export type StripPhoto = { src: string; alt: string };

type PhotoStripProps = {
  photos: StripPhoto[];
};

// A row of photos, black and white. The one under the cursor widens and comes to life
// in colour while the others narrow. The middle photo is the big one until the cursor
// picks another. Inside the active photo the picture drifts a little against the cursor
// for depth. On touch screens the strip stacks and a tap opens a photo.
export function PhotoStrip({ photos }: PhotoStripProps)
{
  const middleIndex = Math.floor((photos.length - 1) / 2);
  const [activeIndex, setActiveIndex] = useState(middleIndex);
  const listRef = useRef<HTMLUListElement>(null);

  // Slide the picture opposite to the cursor inside the active photo (CSS does the moving).
  const onPointerMove = (event: PointerEvent<HTMLLIElement>): void =>
  {
    if (event.pointerType === 'touch')
    {
      return;
    }

    const bounds = event.currentTarget.getBoundingClientRect();
    const offsetX = ((event.clientX - bounds.left) / bounds.width - 0.5) * 2;
    const offsetY = ((event.clientY - bounds.top) / bounds.height - 0.5) * 2;

    event.currentTarget.style.setProperty('--px', offsetX.toFixed(3));
    event.currentTarget.style.setProperty('--py', offsetY.toFixed(3));
  };

  const onPointerLeavePhoto = (event: PointerEvent<HTMLLIElement>): void =>
  {
    event.currentTarget.style.setProperty('--px', '0');
    event.currentTarget.style.setProperty('--py', '0');
  };

  return (
    <ul
      ref={listRef}
      className="photo-strip"
      style={{ '--count': photos.length } as CSSProperties}
      onPointerLeave={() => setActiveIndex(middleIndex)}
    >
      {photos.map((
        photo,
        idx,
      ) => (
        <li
          key={photo.src}
          className="photo-strip__item"
          data-active={idx === activeIndex}
          onPointerEnter={(event) =>
          {
            if (event.pointerType !== 'touch')
            {
              setActiveIndex(idx);
            }
          }}
          onPointerMove={onPointerMove}
          onPointerLeave={onPointerLeavePhoto}
        >
          <button
            type="button"
            className="photo-strip__button"
            aria-label={photo.alt}
            aria-pressed={idx === activeIndex}
            onClick={() => setActiveIndex(idx)}
            onFocus={() => setActiveIndex(idx)}
          >
            <img className="photo-strip__image" src={photo.src} alt="" loading="lazy" decoding="async" />
          </button>
        </li>
      ))}
    </ul>
  );
}
