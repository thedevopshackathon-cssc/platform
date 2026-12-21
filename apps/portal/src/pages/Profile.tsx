import { Link } from 'react-router-dom';
import { WhatsappLogo } from '@phosphor-icons/react';
import theme from 'virtual:app-theme';
import { useSession } from '../session.tsx';

// The first letters of the first two names, for the small badge.
function initials(name: string)
{
  return name
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((word) => word[0]?.toUpperCase() ?? '')
    .join('');
}

// The team on one page: its name, how it logs in, two actions, and everyone on it.
export function Profile()
{
  const { me } = useSession();

  if (!me)
  {
    return null;
  }

  const leader = me.members.find((member) => member.isLeader);
  const people = [...(leader ? [leader] : []), ...me.members.filter((member) => !member.isLeader)];

  return (
    <div className="portal-profile">
      <header className="portal-profile__head">
        <h1>{me.team.name}</h1>
        <p className="portal-profile__login">
          Your team logs in with <strong>{me.loginEmail}</strong> and one shared password.
        </p>
        <div className="portal-profile__actions">
          {theme.urls.whatsapp ? (
            <a className="ak-btn ak-btn--primary" href={theme.urls.whatsapp} target="_blank" rel="noreferrer">
              <WhatsappLogo size={22} weight="fill" aria-hidden="true" />
              Join the WhatsApp group
            </a>
          ) : null}
          <Link className="ak-btn ak-btn--ghost" to="/profile/password">
            Change password
          </Link>
        </div>
      </header>

      <section aria-labelledby="team-members">
        <h2 id="team-members" className="portal-profile__section">
          Team members
        </h2>
        <ul className="portal-roster">
          {people.map((member) => (
            <li key={member.id} className="portal-person">
              <span className="portal-person__badge" aria-hidden="true">
                {initials(member.name)}
              </span>
              <div className="portal-person__who">
                <h3>{member.name}</h3>
                {member.isLeader ? <p className="portal-person__role">Team leader</p> : null}
              </div>
              <dl className="portal-person__facts">
                <div>
                  <dt>Email</dt>
                  <dd>{member.email}</dd>
                </div>
                {member.phone ? (
                  <div>
                    <dt>Phone</dt>
                    <dd className="portal-person__number">{member.phone}</dd>
                  </div>
                ) : null}
                <div>
                  <dt>University</dt>
                  <dd>
                    {member.university}, year {member.year}
                  </dd>
                </div>
              </dl>
            </li>
          ))}
        </ul>
        <p className="portal-profile__note">
          To change a name, phone number or email, message the organisers{theme.urls.whatsapp ? <> in the <a href={theme.urls.whatsapp} target="_blank" rel="noreferrer">WhatsApp group</a></> : ''}.
        </p>
      </section>
    </div>
  );
}
