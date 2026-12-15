import type { AnchorHTMLAttributes, ReactNode } from 'react';
import { ArrowUpRight } from '@phosphor-icons/react/dist/ssr';
import { useMagnetic } from '../effects/useMagnetic.ts';
import './button.css';

type ButtonProps = AnchorHTMLAttributes<HTMLAnchorElement> & {
  href: string;
  variant?: 'primary' | 'ghost';
  size?: 'md' | 'sm' | 'lg';
  magnetic?: boolean;
  // Show the small arrow for links that leave this page.
  external?: boolean;
  children: ReactNode;
};

// A pill-shaped link styled as a button. Every call to action on the site is a link,
// because each one goes somewhere (a section or another app).
export function Button({
  href,
  variant = 'primary',
  size = 'md',
  magnetic = false,
  external = false,
  children,
  className,
  ...rest
}: ButtonProps)
{
  const magneticRef = useMagnetic<HTMLSpanElement>(magnetic);
  const classes = ['btn', `btn--${variant}`, size === 'sm' ? 'btn--sm' : size === 'lg' ? 'btn--lg' : '', className ?? '']
    .filter(Boolean)
    .join(' ');

  return (
    <span ref={magneticRef} className="btn-wrap">
      <a href={href} className={classes} {...rest}>
        {children}
        {external ? <ArrowUpRight size={18} weight="bold" aria-hidden="true" /> : null}
      </a>
    </span>
  );
}
