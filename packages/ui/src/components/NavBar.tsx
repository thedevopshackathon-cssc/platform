import type { MouseEvent } from 'react';
import { List } from '@phosphor-icons/react/dist/ssr';
import { Button } from './Button.tsx';
import './nav-bar.css';

export type NavLink = { href: string; label: string };

type NavBarProps = {
  brandName: string;
  logoSrc: string;
  logoAspect: number;
  homeHref: string;
  links: NavLink[];
  cta: NavLink;
  menuLabel: string;
  magneticCta?: boolean;
};

// Closes the mobile menu after a link inside it is chosen.
function closeMenu(event: MouseEvent<HTMLElement>): void
{
  event.currentTarget.closest('details')?.removeAttribute('open');
}

// Sticky top bar: brand, section links, and the Go to Portal button.
// On narrow screens the links collapse into a menu that works without JavaScript.
export function NavBar({ brandName, logoSrc, logoAspect, homeHref, links, cta, menuLabel, magneticCta = false }: NavBarProps)
{
  return (
    <header className="nav">
      <div className="container nav__bar">
        <a href={homeHref} className="nav__brand" aria-label={brandName}>
          <img src={logoSrc} alt="" className="nav__logo" style={{ aspectRatio: logoAspect }} height="34" />
        </a>

        <nav className="nav__links" aria-label="Primary">
          {links.map((link) => (
            <a key={link.href} href={link.href} className="nav__link">
              {link.label}
            </a>
          ))}
        </nav>

        <div className="nav__actions">
          <Button href={cta.href} size="sm" magnetic={magneticCta} external>
            {cta.label}
          </Button>

          <details className="nav__menu">
            <summary className="nav__menu-button" aria-label={menuLabel}>
              <List size={24} weight="bold" aria-hidden="true" />
            </summary>
            <nav className="nav__panel" aria-label="Mobile">
              {links.map((link) => (
                <a key={link.href} href={link.href} className="nav__panel-link" onClick={closeMenu}>
                  {link.label}
                </a>
              ))}
            </nav>
          </details>
        </div>
      </div>
    </header>
  );
}
