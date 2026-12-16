import type { MouseEvent } from 'react';
import { List } from '@phosphor-icons/react/dist/ssr';
import { Button } from './Button.tsx';
import './nav-bar.css';

export type NavLink = { href: string; label: string };

type NavBarProps = {
  brandName: string;
  logoSrc: string;
  logoAspect: number;
  // The organiser shown after a multiplication sign, for example "The DevOps Hackathon x CSSC".
  partner?: { name: string; logoSrc: string; logoAspect: number };
  homeHref: string;
  links: NavLink[];
  cta: NavLink;
  menuLabel: string;
  // Names of the two navigation areas, for screen readers.
  primaryNavLabel: string;
  mobileNavLabel: string;
  magneticCta?: boolean;
};

// Closes the mobile menu after a link inside it is chosen.
function closeMenu(event: MouseEvent<HTMLElement>): void
{
  event.currentTarget.closest('details')?.removeAttribute('open');
}

// Sticky top bar: brand, section links, and the Go to Portal button.
// On narrow screens the links collapse into a menu that works without JavaScript.
export function NavBar({ brandName, logoSrc, logoAspect, partner, homeHref, links, cta, menuLabel, primaryNavLabel, mobileNavLabel, magneticCta = false }: NavBarProps)
{
  return (
    <header className="nav">
      <div className="container nav__bar">
        <a href={homeHref} className="nav__brand" aria-label={brandName}>
          <img src={logoSrc} alt="" className="nav__logo" style={{ aspectRatio: logoAspect }} height="34" />
        </a>

        {partner ? (
          <span className="nav__partner">
            <span className="nav__times" aria-hidden="true">
              &times;
            </span>
            <img
              src={partner.logoSrc}
              alt={partner.name}
              className="nav__partner-logo"
              style={{ aspectRatio: partner.logoAspect }}
              height="40"
            />
          </span>
        ) : null}

        <nav className="nav__links" aria-label={primaryNavLabel}>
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
            <nav className="nav__panel" aria-label={mobileNavLabel}>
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
