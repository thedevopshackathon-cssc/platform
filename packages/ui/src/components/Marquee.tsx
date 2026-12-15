import './marquee.css';

type MarqueeProps = {
  items: string[];
  label: string;
};

// One slow ticker band. The list is repeated so the loop has no visible seam.
// The repeat is hidden from assistive tech, and with reduced motion the band
// stops and simply wraps.
export function Marquee({ items, label }: MarqueeProps)
{
  const renderList = (hidden: boolean) => (
    <ul className="marquee__list" aria-hidden={hidden || undefined}>
      {items.map((item) => (
        <li key={item} className="marquee__item">
          {item}
        </li>
      ))}
    </ul>
  );

  return (
    <section className="marquee" aria-label={label}>
      <div className="marquee__track">
        {renderList(false)}
        {renderList(true)}
      </div>
    </section>
  );
}
