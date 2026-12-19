import { Link } from 'react-router-dom';
import { Envelope, GraduationCap, Phone, Scroll } from '@phosphor-icons/react';
import { useSession } from '../session.tsx';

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
      </header>

      <ul className="portal-members">
        {people.map((member) => (
          <li key={member.id} className="portal-member">
            <div className="portal-member__top">
              <h2>{member.name}</h2>
              {member.isLeader ? <span className="portal-member__leader">Leader</span> : null}
            </div>
            <p>{member.email}</p>
            {member.phone ? (
              <p className="portal-member__phone">
                <Phone size={16} aria-hidden="true" />
                {member.phone}
              </p>
            ) : null}
            <span className="portal-pill">
              Year {member.year}
              <Scroll size={16} aria-hidden="true" />
            </span>
          </li>
        ))}
      </ul>
    </div>
  );
}
