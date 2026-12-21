import type { ReactElement } from 'react';
import type { SiteData } from '@hackathon/theme';
import { themeAsset } from '../assetUrl.ts';
import './footer.css';

type SectionProps = { data: SiteData };

// Instagram glyph: rounded frame, lens and flash dot.
function InstagramIcon()
{
  return (
    <svg viewBox="0 0 24 24" aria-hidden="true" focusable="false">
      <rect x="2.5" y="2.5" width="19" height="19" rx="5.5" fill="none" stroke="currentColor" strokeWidth="2" />
      <circle cx="12" cy="12" r="4.4" fill="none" stroke="currentColor" strokeWidth="2" />
      <circle cx="17.6" cy="6.4" r="1.3" fill="currentColor" />
    </svg>
  );
}

// LinkedIn glyph: rounded square with the "in" mark cut out.
function LinkedInIcon()
{
  return (
    <svg viewBox="0 0 24 24" aria-hidden="true" focusable="false">
      <path
        fill="currentColor"
        d="M20.447 20.452h-3.554v-5.569c0-1.328-.027-3.037-1.852-3.037-1.853 0-2.136 1.445-2.136 2.939v5.667H9.351V9h3.414v1.561h.046c.477-.9 1.637-1.85 3.37-1.85 3.601 0 4.267 2.37 4.267 5.455v6.286zM5.337 7.433a2.062 2.062 0 01-2.063-2.065 2.064 2.064 0 112.063 2.065zm1.782 13.019H3.555V9h3.564v11.452zM22.225 0H1.771C.792 0 0 .774 0 1.729v20.542C0 23.227.792 24 1.771 24h20.451C23.2 24 24 23.227 24 22.271V1.729C24 .774 23.2 0 22.222 0h.003z"
      />
    </svg>
  );
}

export function Footer({ data }: SectionProps)
{
  const { copy, assets } = data.theme;
  const { links } = data.event;
  const { committee } = data.event.event;

  // Only the social links that are filled in on the event config are shown.
  const socialLinks = [
    links.instagram ? { href: links.instagram, label: copy.footer.instagramLabel, icon: <InstagramIcon /> } : null,
    links.linkedin ? { href: links.linkedin, label: copy.footer.linkedinLabel, icon: <LinkedInIcon /> } : null,
  ].filter((link): link is { href: string; label: string; icon: ReactElement } => link !== null);

  return (
    <footer className="footer">
      <div className="container footer__grid">
        <div className="footer__organiser">
          {committee.logo ? (
            <img
              className="footer__organiser-logo"
              src={`${import.meta.env.BASE_URL}event/${committee.logo}`}
              alt={committee.name}
              style={{ aspectRatio: committee.logoAspect ?? 2.2 }}
            />
          ) : null}
          <p className="footer__about">{copy.footer.organiserAbout}</p>

          {socialLinks.length > 0 ? (
            <>
              <h2 className="footer__connect">{copy.footer.connectTitle}</h2>
              <ul className="footer__social">
                {socialLinks.map((link) => (
                  <li key={link.href}>
                    <a href={link.href} target="_blank" rel="noopener noreferrer" aria-label={link.label}>
                      {link.icon}
                    </a>
                  </li>
                ))}
              </ul>
            </>
          ) : null}
        </div>

        <div className="footer__event">
          <a href="#top" className="footer__logo" aria-label={copy.brandLine}>
            <img src={themeAsset(assets.logo)} alt="" style={{ aspectRatio: assets.logoAspect }} />
          </a>
          <p className="footer__about">{copy.footer.eventAbout}</p>
        </div>
      </div>

      <div className="container footer__legal">
        <p>
          &copy; {data.event.event.year} {committee.name}
        </p>
        <p>
          <a href="#privacy">{copy.privacy.title}</a>
        </p>
      </div>
    </footer>
  );
}
