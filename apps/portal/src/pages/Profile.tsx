import { Link } from 'react-router-dom';
import { Envelope, GraduationCap, Phone } from '@phosphor-icons/react';
import theme from 'virtual:app-theme';
import { useSession } from '../session.tsx';

// The first letters of the first two names, for the round badge.
function initials(name: string)
{
  return name
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((word) => word[0]?.toUpperCase() ?? '')
    .join('');
}

// The team on one page: its name, how it logs in, and every member.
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
        <ul className="portal-pills">
          <li>
            <Envelope size={18} aria-hidden="true" />
            {me.loginEmail}
          </li>
          {leader?.university ? (
            <li>
              <GraduationCap size={18} aria-hidden="true" />
              {leader.university}
            </li>
          ) : null}
        </ul>
        <Link className="ak-btn ak-btn--primary portal-profile__change" to="/profile/password">
          Change password
        </Link>
        <p className="portal-hint">Everyone on the team logs in with this email and the team password.</p>
        <p className="portal-hint">Need to change a name, phone number or email? Message the organisers in the <a href={theme.urls.whatsapp} target="_blank" rel="noreferrer">WhatsApp group</a>.</p>
      </header>

      <ul className="portal-members">
        {people.map((member) => (
          <li key={member.id} className="portal-member">
            <div className="portal-member__inner">
              <span className="portal-member__avatar" aria-hidden="true">
                {initials(member.name)}
              </span>
              <h2>{member.name}</h2>
              <p className="portal-member__role">{member.isLeader ? 'Team leader' : 'Team member'}</p>
              <ul className="portal-member__facts">
                <li>
                  <Envelope size={18} aria-hidden="true" />
                  {member.email}
                </li>
                {member.phone ? (
                  <li>
                    <Phone size={18} aria-hidden="true" />
                    {member.phone}
                  </li>
                ) : null}
                <li>
                  <GraduationCap size={18} aria-hidden="true" />
                  {member.university}, year {member.year}
                </li>
              </ul>
            </div>
          </li>
        ))}
      </ul>
    </div>
  );
}
