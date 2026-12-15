import './section-heading.css';

type SectionHeadingProps = {
  id: string;
  title: string;
  intro?: string;
};

// Section title plus one line of context. The id lets aria-labelledby point at it.
export function SectionHeading({ id, title, intro }: SectionHeadingProps)
{
  return (
    <div className="section-heading">
      <h2 id={id} className="section-heading__title">
        {title}
      </h2>
      {intro ? <p className="section-heading__intro">{intro}</p> : null}
    </div>
  );
}
