import type { CSSProperties, ElementType, ReactNode } from 'react';

type RevealProps = {
  as?: ElementType;
  // Delay in milliseconds, for staggering siblings.
  delay?: number;
  enabled?: boolean;
  className?: string;
  children: ReactNode;
};

// Marks an element to fade up the first time it scrolls into view.
// useRevealOnScroll() (called once, near the page root) does the observing.
export function Reveal({ as: Tag = 'div', delay = 0, enabled = true, className, children }: RevealProps)
{
  const style = delay > 0 ? ({ '--reveal-delay': `${delay}ms` } as CSSProperties) : undefined;

  return (
    <Tag className={className} data-reveal={enabled ? '' : undefined} style={style}>
      {children}
    </Tag>
  );
}
