// The phone build's backend (gui/mobile.go): the Wails bindings and runtime the
// frontend calls, over HTTP instead. Installing them as window.go and
// window.runtime lets api.ts work unchanged.

/** What the Android and iOS shells offer the page */
interface Native {
  fullscreen(on: boolean): void;
  running(on: boolean): void;
  open(url: string): void;
  /** Android only: its web view gives pages no clipboard */
  clipboard?(): string;
}

interface RemoteWindow {
  wisRemote?: boolean;
  go?: unknown;
  runtime?: unknown;
  /** The Android shell's JavaScript interface */
  WisNative?: Native;
  /** The iOS shell's message handler */
  webkit?: { messageHandlers?: { wis?: { postMessage(message: unknown): void } } };
  /** The Android back button: true when the page went back by itself */
  wisBack?: () => boolean;
}

// the tests render without a window
const w = (typeof window === 'undefined' ? {} : window) as unknown as RemoteWindow;

/** Whether this is the phone build */
export const isRemote = (): boolean => w.wisRemote === true;

function native(name: 'fullscreen' | 'running' | 'open', value: boolean | string): boolean {
  if (w.WisNative) {
    (w.WisNative[name] as (v: boolean | string) => void)(value);
    return true;
  }
  const ios = w.webkit?.messageHandlers?.wis;
  ios?.postMessage({ name, value });
  return ios !== undefined;
}

async function call(method: string, args: unknown[]): Promise<unknown> {
  const response = await fetch('/api/call', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ method, args }),
  });
  if (!response.ok) throw new Error(`${response.status}`);
  const { result, error } = (await response.json()) as { result?: unknown; error?: string };
  if (error !== undefined) throw new Error(error);
  return result;
}

function back(): boolean {
  if (document.querySelector('dialog[open]') || document.querySelector('.reader')) {
    const target = document.querySelector('dialog[open]');
    if (target instanceof HTMLDialogElement) target.requestClose?.();
    else window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
    return true;
  }
  const series = document.querySelector<HTMLButtonElement>('.library-back');
  series?.click();
  return series !== null;
}

export function installRemote(): void {
  document.documentElement.classList.add('remote');
  const source = new EventSource('/api/events');
  let running = false;
  source.addEventListener('state', (e) => {
    // a running download keeps the phone awake, or the app alive in the background
    const now = (JSON.parse((e as MessageEvent<string>).data) as { running: boolean }).running;
    if (now !== running) native('running', (running = now));
  });
  w.go = { main: { App: new Proxy({}, { get: (_, method: string) => (...args: unknown[]) => call(method, args) }) } };
  w.runtime = {
    EventsOnMultiple: (event: string, callback: (data: unknown) => void) =>
      source.addEventListener(event, (e) => callback(JSON.parse((e as MessageEvent<string>).data))),
    BrowserOpenURL: (url: string) => {
      if (!native('open', url)) window.open(url, '_blank', 'noopener');
    },
    ClipboardGetText: async () => w.WisNative?.clipboard?.() ?? navigator.clipboard.readText(),
    WindowFullscreen: () => native('fullscreen', true),
    WindowUnfullscreen: () => native('fullscreen', false),
  };
  w.wisBack = back;
}
