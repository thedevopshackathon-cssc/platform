import './accordion.css';

export type AccordionItem = { question: string; answer: string };

// Question and answer list built on <details>, so it works without JavaScript
// and with the keyboard out of the box.
export function Accordion({ items }: { items: AccordionItem[] })
{
  return (
    <div className="accordion">
      {items.map((item) => (
        <details key={item.question} className="accordion__item">
          <summary className="accordion__question">{item.question}</summary>
          <p className="accordion__answer">{item.answer}</p>
        </details>
      ))}
    </div>
  );
}
