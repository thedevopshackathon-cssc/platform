import { useNow } from '@hackathon/ui';
import type { SiteData } from '@hackathon/theme';
import { themeAsset } from '../assetUrl.ts';
import './footer.css';

type SectionProps = { data: SiteData };

export function Footer({ data }: SectionProps)
{
  const { copy, assets } = data.theme;
  const { links, urls } = data.event;
  const now = useNow();

  // The leaderboard link appears once Round 1 has started (checked in the browser).
  const roundOneStarted = now !== null && now >= Date.parse(data.event.dates.round1Start);

  const footerLinks = [
    links.rules ? { href: links.rules, label: copy.footer.rulesLabel } : null,
    links.community ? { href: links.community, label: copy.footer.communityLabel } : null,
    roundOneStarted ? { href: urls.leaderboard, label: copy.footer.leaderboardLabel } : null,
    links.repository ? { href: links.repository, label: copy.footer.repositoryLabel } : null,
  ].filter((link): link is { href: string; label: string } => link !== null);

  return (
    <footer className="footer">
      <div className="container footer__grid">
        <div className="footer__brand">
          <a href="#top" className="footer__logo" aria-label={copy.brandLine}>
            <img src={themeAsset(assets.logo)} alt="" style={{ aspectRatio: assets.logoAspect }} height="44" />
          </a>
          <p className="footer__about">{copy.footer.about}</p>
          {data.event.event.committee.logo ? (
            <img
              className="footer__organiser"
              src={`${import.meta.env.BASE_URL}event/${data.event.event.committee.logo}`}
              alt={data.event.event.committee.name}
              style={{ aspectRatio: data.event.event.committee.logoAspect ?? 2.2 }}
              height="48"
            />
          ) : null}
        </div>

        <nav className="footer__links" aria-label={copy.a11y.footerNav}>
          {footerLinks.map((link) => (
            <a key={link.href} href={link.href}>
              {link.label}
            </a>
          ))}
          <a href={`mailto:${data.event.event.committee.email}`}>{copy.footer.contactLabel}</a>
        </nav>
      </div>

      <div className="container footer__legal">
        <p>
          &copy; {data.event.event.year} {data.event.event.committee.name}
        </p>
      </div>
    </footer>
  );
}
