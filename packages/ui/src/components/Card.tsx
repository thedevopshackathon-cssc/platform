import type { HTMLAttributes, ReactNode } from 'react';
import './card.css';

type CardProps = HTMLAttributes<HTMLElement> & {
  as?: 'div' | 'article' | 'li';
  // Lights the border under the cursor when a parent uses useGlow().
  glow?: boolean;
  children: ReactNode;
};

// A raised surface. Use it only where grouping helps; plain spacing is the default.
export function Card({ as: Tag = 'div', glow = false, className, children, ...rest }: CardProps)
{
  return (
    <Tag
      className={['card', className ?? ''].filter(Boolean).join(' ')}
      data-glow={glow ? '' : undefined}
      {...rest}
    >
      {children}
    </Tag>
  );
}
