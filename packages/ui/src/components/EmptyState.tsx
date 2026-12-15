import type { ReactNode } from 'react';
import './empty-state.css';

type EmptyStateProps = {
  imageSrc: string;
  // Describe the picture, or pass an empty string when it is purely decorative.
  imageAlt: string;
  title: string;
  body?: string;
  children?: ReactNode;
};

// Shown instead of a list when there is nothing to show yet: challenges not released,
// or a frozen leaderboard. The picture comes from the theme pack (assets.waiting),
// the words from theme copy (copy.states), so a new edition re-skins it for free.
export function EmptyState({ imageSrc, imageAlt, title, body, children }: EmptyStateProps)
{
  return (
    <div className="empty-state" role="status">
      <img className="empty-state__image" src={imageSrc} alt={imageAlt} width="800" height="450" loading="lazy" />
      <h2 className="empty-state__title">{title}</h2>
      {body ? <p className="empty-state__body">{body}</p> : null}
      {children}
    </div>
  );
}
