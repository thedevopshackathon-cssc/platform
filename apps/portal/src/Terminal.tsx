import { useEffect, useRef, useState, type ReactNode } from 'react';
import { Terminal } from '@xterm/xterm';

type Status = 'connecting' | 'open' | 'reconnecting' | 'lost';

const encoder = new TextEncoder();
const maxAttempts = 8;

// Reads a CSS variable set by the theme.
function cssVariable(name: string): string
{
  return getComputedStyle(document.documentElement).getPropertyValue(name).trim();
}

type TerminalViewProps = {
  // Path of the WebSocket for this machine, from opening the challenge.
  streamUrl: string;
  // Anything to show beside the connection status, such as a reset button.
  extra?: ReactNode;
};

// The team's machine in the browser. Keystrokes go to the server, which edits the line and runs the commands. The screen is
// fixed at 90 by 24, the size nano draws for, so wide tables such as docker ps fit.
export function TerminalView({
  streamUrl,
  extra,
}: TerminalViewProps)
{
  const container = useRef<HTMLDivElement>(null);
  const [status, setStatus] = useState<Status>('connecting');

  useEffect(() =>
  {
    const element = container.current;

    if (!element)
    {
      return undefined;
    }

    // Step 1: the screen, coloured from the theme.
    const screen = new Terminal({
      cols: 90,
      rows: 24,
      cursorBlink: true,
      cursorStyle: 'block',
      fontFamily: cssVariable('--font-terminal') || cssVariable('--font-mono') || 'monospace',
      fontSize: 14,
      lineHeight: 1.2,
      scrollback: 2000,
      theme: {
        background: cssVariable('--color-terminal-bg'),
        foreground: cssVariable('--color-terminal-text'),
        cursor: cssVariable('--color-accent'),
        selectionBackground: 'rgba(255, 255, 255, 0.18)',
        green: cssVariable('--color-terminal-prompt'),
        brightGreen: cssVariable('--color-terminal-prompt'),
        red: cssVariable('--color-terminal-error'),
        brightRed: cssVariable('--color-terminal-error'),
        blue: cssVariable('--color-terminal-path'),
        brightBlue: cssVariable('--color-terminal-path'),
        yellow: cssVariable('--color-accent'),
        brightYellow: cssVariable('--color-accent'),
        cyan: '#5eead4',
        brightCyan: '#99f6e4',
        magenta: '#c4b5fd',
        brightMagenta: '#ddd6fe',
        brightBlack: '#6b7280',
      },
    });

    screen.open(element);

    // The terminal text cannot be selected or copied out, so answers have to be worked out, not pasted from a peer's screen.
    const noCopy = (event: Event) => event.preventDefault();
    element.addEventListener('copy', noCopy);
    element.addEventListener('cut', noCopy);
    element.addEventListener('contextmenu', noCopy);
    element.addEventListener('selectstart', noCopy);
    // Mouse presses never reach the terminal's own selection code, but a click still gives the terminal the keyboard.
    const noSelect = (event: MouseEvent) =>
    {
      event.preventDefault();
      event.stopPropagation();
      screen.focus();
    };

    element.addEventListener('mousedown', noSelect, true);

    // Make the 90 by 24 screen fit the pane by adjusting the font size. The terminal measures its new letter size a moment
    // after a change, so the fit runs again on the next frames until the size stops changing.
    let frame = 0;
    const fitFont = (round = 0) =>
    {
      const grid = element.querySelector<HTMLElement>('.xterm-screen');

      if (!grid || grid.offsetWidth === 0 || grid.offsetHeight === 0)
      {
        return;
      }

      const current = screen.options.fontSize ?? 14;
      const widthScale = (element.clientWidth - 24) / grid.offsetWidth;
      const heightScale = element.clientHeight > 0 ? (element.clientHeight - 16) / grid.offsetHeight : widthScale;
      const target = Math.max(9, Math.min(30, Math.floor(current * Math.min(widthScale, heightScale) * 10) / 10));

      if (Math.abs(target - current) > 0.2)
      {
        screen.options.fontSize = target;

        if (round < 8)
        {
          window.cancelAnimationFrame(frame);
          frame = window.requestAnimationFrame(() => fitFont(round + 1));
        }
      }
    };
    const observer = new ResizeObserver(() => fitFont());

    observer.observe(element);
    void document.fonts.ready.then(() => fitFont());

    // Step 2: the connection, which comes back by itself if it drops.
    let socket: WebSocket | null = null;
    let attempts = 0;
    let stopped = false;
    let timer: number | undefined;

    const connect = () =>
    {
      const scheme = window.location.protocol === 'https:' ? 'wss:' : 'ws:';

      socket = new WebSocket(`${scheme}//${window.location.host}${streamUrl}`);
      socket.binaryType = 'arraybuffer';

      socket.onopen = () =>
      {
        attempts = 0;
        setStatus('open');
        screen.focus();
      };

      socket.onmessage = (message: MessageEvent<ArrayBuffer>) =>
      {
        screen.write(new Uint8Array(message.data));
      };

      socket.onclose = () =>
      {
        if (stopped)
        {
          return;
        }

        attempts += 1;

        if (attempts > maxAttempts)
        {
          setStatus('lost');

          return;
        }

        setStatus('reconnecting');
        timer = window.setTimeout(connect, Math.min(500 * 2 ** attempts, 8000));
      };
    };

    // Step 3: keystrokes out, in pieces small enough for the server's limit (a paste can be long).
    const keys = screen.onData((data) =>
    {
      if (socket?.readyState !== WebSocket.OPEN)
      {
        return;
      }

      const bytes = encoder.encode(data);

      for (let start = 0; start < bytes.length; start += 4096)
      {
        socket.send(bytes.slice(start, start + 4096));
      }
    });

    // Browsers treat Ctrl+X as "cut" and Ctrl+C as "copy", so the terminal library may not send them on. nano needs Ctrl+X
    // to exit and the shell needs Ctrl+C to cancel, so always send them.
    const sendRaw = (text: string) =>
    {
      if (socket?.readyState === WebSocket.OPEN)
      {
        socket.send(encoder.encode(text));
      }
    };

    screen.attachCustomKeyEventHandler((event) =>
    {
      const plainControl = event.ctrlKey && !event.shiftKey && !event.altKey && !event.metaKey;

      if (event.type !== 'keydown' || !plainControl)
      {
        return true;
      }
      if (event.key.toLowerCase() === 'x')
      {
        event.preventDefault();
        sendRaw('\x18');

        return false;
      }
      return true;
    });

    connect();

    return () =>
    {
      stopped = true;
      window.clearTimeout(timer);
      keys.dispose();
      element.removeEventListener('copy', noCopy);
      element.removeEventListener('cut', noCopy);
      element.removeEventListener('contextmenu', noCopy);
      element.removeEventListener('selectstart', noCopy);
      element.removeEventListener('mousedown', noSelect, true);
      window.cancelAnimationFrame(frame);
      observer.disconnect();
      socket?.close();
      screen.dispose();
    };
  }, [streamUrl]);

  return (
    <div className="portal-terminal">
      <div className="portal-terminal__bar">
        <span className="portal-terminal__title">
          <span className={`portal-terminal__dot portal-terminal__dot--${status}`} aria-hidden="true" />
          Terminal
        </span>
        <span className="portal-terminal__right">
          <span role="status">
            {status === 'open' ? 'Connected' : status === 'connecting' ? 'Connecting' : status === 'reconnecting' ? 'Connection lost, reconnecting' : 'Connection lost. Your progress is saved. Reload the page to reconnect.'}
          </span>
          {extra}
        </span>
      </div>
      <div ref={container} className="portal-terminal__screen" aria-label="Terminal" />
    </div>
  );
}
