import { useCallback, useEffect, useRef, useState, type ButtonHTMLAttributes, type CSSProperties, type ReactNode } from 'react';
import theme from 'virtual:app-theme';

type ShellProps = {
  // Short name of the app, shown beside the logo.
  app: string;
  nav?: ReactNode;
  actions?: ReactNode;
  // A strip between the header and the page, such as a message from the organisers.
  banner?: ReactNode;
  wide?: boolean;
  children: ReactNode;
};

// Page frame: header with the logo, then the content.
export function Shell({
  app,
  nav,
  actions,
  banner,
  wide = false,
  children,
}: ShellProps)
{
  return (
    <div className="ak-page">
      <header className="ak-header">
        <div className="ak-header__inner">
          <a className="ak-brand" href="/" aria-label={`${theme.eventName} ${app}`}>
            <img src={`/theme/${theme.logo}`} alt="" width={Math.round(26 * theme.logoAspect)} height={26} />
            <span className="ak-brand__app">{app}</span>
            {theme.committee.logo ? (
              <>
                <span className="ak-brand__times" aria-hidden="true">
                  ×
                </span>
                <img className="ak-brand__partner" src={`/event/${theme.committee.logo}`} alt={theme.committee.name} width={Math.round(30 * theme.committee.logoAspect)} height={30} />
              </>
            ) : null}
          </a>
          <nav className="ak-nav" aria-label="Main">
            {nav}
          </nav>
          <div className="ak-header__actions">{actions}</div>
        </div>
      </header>
      {banner}
      <main className={wide ? 'ak-main ak-main--wide' : 'ak-main'}>{children}</main>
    </div>
  );
}

type PanelProps = {
  title?: string;
  actions?: ReactNode;
  children: ReactNode;
  className?: string;
};

export function Panel({
  title,
  actions,
  children,
  className,
}: PanelProps)
{
  return (
    <section className={`ak-panel ${className ?? ''}`}>
      {title || actions ? (
        <div className="ak-panel__head">
          {title ? <h2 className="ak-panel__title">{title}</h2> : <span />}
          {actions}
        </div>
      ) : null}
      {children}
    </section>
  );
}

type FieldProps = {
  label: string;
  error?: string;
  hint?: string;
  htmlFor: string;
  children: ReactNode;
};

// A label, a control and its error message, tied together for screen readers.
export function Field({
  label,
  error,
  hint,
  htmlFor,
  children,
}: FieldProps)
{
  return (
    <div className="ak-field" data-invalid={error ? 'true' : undefined}>
      <label className="ak-field__label" htmlFor={htmlFor}>
        {label}
      </label>
      {children}
      {hint && !error ? <p className="ak-field__hint">{hint}</p> : null}
      {error ? (
        <p className="ak-field__error" id={`${htmlFor}-error`} role="alert">
          {error}
        </p>
      ) : null}
    </div>
  );
}

export function Notice({
  kind = 'info',
  children,
}: {
  kind?: 'info' | 'error' | 'success';
  children: ReactNode;
})
{
  return (
    <div className={`ak-notice ak-notice--${kind}`} role={kind === 'error' ? 'alert' : 'status'}>
      {children}
    </div>
  );
}

export function Spinner({ label = 'Loading' }: { label?: string })
{
  return (
    <span className="ak-spinner" role="status">
      <span className="ak-spinner__ring" aria-hidden="true" />
      <span className="ak-visually-hidden">{label}</span>
    </span>
  );
}

export function Badge({
  tone = 'neutral',
  children,
}: {
  tone?: 'neutral' | 'easy' | 'medium' | 'hard' | 'success' | 'warning' | 'error';
  children: ReactNode;
})
{
  return <span className={`ak-badge ak-badge--${tone}`}>{children}</span>;
}

type AppButtonProps = ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: 'primary' | 'ghost' | 'danger';
  busy?: boolean;
};

export function AppButton({
  variant = 'primary',
  busy = false,
  children,
  className,
  disabled,
  ...rest
}: AppButtonProps)
{
  return (
    <button className={`ak-btn ak-btn--${variant} ${className ?? ''}`} disabled={disabled || busy} aria-busy={busy || undefined} {...rest}>
      {busy ? <span className="ak-spinner__ring ak-spinner__ring--small" aria-hidden="true" /> : null}
      {children}
    </button>
  );
}

type ConfirmProps = {
  open: boolean;
  title: string;
  confirmLabel: string;
  busy?: boolean;
  onConfirm: () => void;
  onCancel: () => void;
  children: ReactNode;
};

// A confirmation step before something that cannot be undone, such as a release. Built on the native dialog element, so
// focus is trapped and Escape closes it.
export function ConfirmDialog({
  open,
  title,
  confirmLabel,
  busy,
  onConfirm,
  onCancel,
  children,
}: ConfirmProps)
{
  const dialog = useRef<HTMLDialogElement>(null);

  useEffect(() =>
  {
    const element = dialog.current;

    if (!element)
    {
      return;
    }
    if (open && !element.open)
    {
      element.showModal();
    }
    if (!open && element.open)
    {
      element.close();
    }
  }, [open]);

  return (
    <dialog ref={dialog} className="ak-dialog" onClose={onCancel} aria-labelledby="ak-dialog-title">
      <h2 id="ak-dialog-title" className="ak-dialog__title">
        {title}
      </h2>
      <div className="ak-dialog__body">{children}</div>
      <div className="ak-dialog__actions">
        <AppButton variant="ghost" type="button" onClick={onCancel}>
          Cancel
        </AppButton>
        <AppButton type="button" busy={busy} onClick={onConfirm}>
          {confirmLabel}
        </AppButton>
      </div>
    </dialog>
  );
}

export function formatTime(value: string | null | undefined): string
{
  if (!value)
  {
    return '';
  }

  return new Date(value).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' });
}

export type Load<Data> = {
  data: Data | null;
  error: Error | null;
  loading: boolean;
  reload: () => void;
};

type LoadState<Data> = {
  data: Data | null;
  error: Error | null;
  // Which request this result belongs to, so a result for old inputs is never shown as current.
  key: string;
};

// Loads data when the component appears, again whenever the inputs change, and again whenever reload() is called.
export function useLoad<Data>(
  fetcher: () => Promise<Data>,
  deps: unknown[] = [],
): Load<Data>
{
  const [tick, setTick] = useState(0);
  const [state, setState] = useState<LoadState<Data>>({ data: null, error: null, key: '' });
  const key = `${JSON.stringify(deps)}#${tick}`;

  useEffect(() =>
  {
    let cancelled = false;

    fetcher()
      .then((value) =>
      {
        if (!cancelled)
        {
          setState({ data: value, error: null, key });
        }
      })
      .catch((failure: Error) =>
      {
        if (!cancelled)
        {
          setState((previous) => ({ data: previous.data, error: failure, key }));
        }
      });

    return () =>
    {
      cancelled = true;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key]);

  const reload = useCallback(() => setTick((value) => value + 1), []);

  return { data: state.data, error: state.error, loading: state.key !== key, reload };
}

// Opens a server-sent events stream that comes back by itself. The browser's own EventSource gives up for good after
// some failures (for example while the server restarts), so this reopens it with a growing pause.
// onStatus(true) is called on every (re)connect, which is the moment to refetch anything missed.
export function openEventStream(
  path: string,
  listeners: Record<string, (data: unknown) => void>,
  onStatus?: (connected: boolean) => void,
): () => void
{
  let source: EventSource | null = null;
  let timer: number | undefined;
  let attempts = 0;
  let stopped = false;

  const connect = () =>
  {
    source = new EventSource(path);
    source.onopen = () =>
    {
      attempts = 0;
      onStatus?.(true);
    };

    for (const [name, handler] of Object.entries(listeners))
    {
      source.addEventListener(name, (event) =>
      {
        try
        {
          handler(JSON.parse((event as MessageEvent<string>).data));
        }
        catch
        {
          // A message that is not valid JSON is ignored.
        }
      });
    }

    source.onerror = () =>
    {
      onStatus?.(false);
      source?.close();

      if (stopped)
      {
        return;
      }

      attempts += 1;
      timer = window.setTimeout(connect, Math.min(1000 * 2 ** Math.min(attempts, 4), 15000));
    };
  };

  connect();

  return () =>
  {
    stopped = true;
    window.clearTimeout(timer);
    source?.close();
  };
}

type PageHeadProps = {
  title: string;
  lead?: ReactNode;
  actions?: ReactNode;
};

// The top of a page: the title, a line of explanation and any actions on the right.
export function PageHead({
  title,
  lead,
  actions,
}: PageHeadProps)
{
  return (
    <div className="ak-pagehead">
      <div className="ak-pagehead__text">
        <h1 className="ak-title">{title}</h1>
        {lead ? <p className="ak-lead">{lead}</p> : null}
      </div>
      {actions ? <div className="ak-pagehead__actions">{actions}</div> : null}
    </div>
  );
}

type AuthLayoutProps = {
  // A long form (such as registration) scrolls on the right while the event stays in view on the left.
  tall?: boolean;
  title: string;
  steps: string[];
  children: ReactNode;
};

// Sign-in and registration: the event on the left, the form on the right.
export function AuthLayout({
  tall = false,
  title,
  steps,
  children,
}: AuthLayoutProps)
{
  return (
    <div className={tall ? 'ak-auth ak-auth--tall' : 'ak-auth'}>
      <aside className="ak-auth__aside" style={{ '--auth-mesh': `url(/theme/${theme.mesh})` } as CSSProperties}>
        <p className="ak-auth__headline">{theme.tagline}</p>
        <ol className="ak-auth__steps">
          {steps.map((step) => (
            <li key={step}>{step}</li>
          ))}
        </ol>
      </aside>
      <section className={tall ? 'ak-auth__main ak-auth__main--tall' : 'ak-auth__main'}>
        <h1 className="ak-title">{title}</h1>
        {children}
      </section>
    </div>
  );
}

type PagerProps = {
  // The page being shown, counting from 1.
  page: number;
  pages: number;
  onChange: (page: number) => void;
};

// Previous and next arrows with a numbered circle for every page. Nothing is drawn when everything fits on one page.
export function Pager({
  page,
  pages,
  onChange,
}: PagerProps)
{
  if (pages <= 1)
  {
    return null;
  }

  return (
    <nav className="ak-pager" aria-label="Pages">
      <button type="button" className="ak-pager__arrow" aria-label="Previous page" disabled={page <= 1} onClick={() => onChange(page - 1)}>
        <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" strokeWidth="2.4" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
          <path d="M15 5l-7 7 7 7" />
        </svg>
      </button>
      {Array.from({ length: pages }, (
        _unused,
        index,
      ) => (
        <button key={index} type="button" className="ak-pager__page" aria-label={`Page ${index + 1}`} aria-current={index + 1 === page ? 'page' : undefined} onClick={() => onChange(index + 1)}>
          {index + 1}
        </button>
      ))}
      <button type="button" className="ak-pager__arrow" aria-label="Next page" disabled={page >= pages} onClick={() => onChange(page + 1)}>
        <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" strokeWidth="2.4" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
          <path d="M9 5l7 7-7 7" />
        </svg>
      </button>
    </nav>
  );
}
