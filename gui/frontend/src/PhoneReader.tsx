// The reader's controls on a phone (Library.tsx holds the reader itself). The pages
// take the whole screen; a tap shows or hides two overlays, so nothing moves under
// the finger. While they're hidden a status line says where the reader is, with the
// clock and the battery in full screen, as the system's own bar is hidden then.

import { useEffect, useState, type ReactNode } from 'react';
import { ChevronIcon, ExpandIcon, ShrinkIcon } from './icons';
import { useI18n } from './i18n/react';
import { isRemote } from './remote';

const NARROW = '(max-width: 720px)';

/** Whether the reader shows its phone layout: the phone build, or a narrow window */
export function usePhone(): boolean {
  const [narrow, setNarrow] = useState(() => typeof window !== 'undefined' && window.matchMedia(NARROW).matches);
  useEffect(() => {
    const query = window.matchMedia(NARROW);
    const onChange = () => setNarrow(query.matches);
    query.addEventListener('change', onChange);
    return () => query.removeEventListener('change', onChange);
  }, []);
  return narrow || isRemote();
}

interface Battery {
  level: number;
  charging: boolean;
}

/** The time as the phone writes it, kept to the minute */
function useClock(): string {
  const now = () => new Date().toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
  const [time, setTime] = useState(now);
  useEffect(() => {
    const timer = setInterval(() => setTime(now()), 5000);
    return () => clearInterval(timer);
  }, []);
  return time;
}

/** The battery the shell reports (window.wisBattery and its event); null without one */
function useBattery(): Battery | null {
  const read = () => (typeof window === 'undefined' ? null : ((window as unknown as { wisBattery?: Battery }).wisBattery ?? null));
  const [battery, setBattery] = useState(read);
  useEffect(() => {
    const onChange = () => setBattery(read());
    window.addEventListener('wisbattery', onChange);
    return () => window.removeEventListener('wisbattery', onChange);
  }, []);
  return battery;
}

export interface PhoneChapter {
  path: string;
  name: string;
}

interface Props {
  series: string;
  chapter: string;
  chapterPath: string;
  chapters: PhoneChapter[];
  page: number;
  total: number;
  full: boolean;
  shown: boolean;
  hasPrev: boolean;
  hasNext: boolean;
  onBack: () => void;
  onFull: () => void;
  onPrev: () => void;
  onNext: () => void;
  onChapter: (path: string) => void;
  onPage: (page: number) => void;
  /** The buttons that depend on what is read: the text's size, or the pages' mode */
  tools: ReactNode;
}

export function PhoneControls(p: Props) {
  const { t } = useI18n();
  const time = useClock();
  const battery = useBattery();
  // says what the button just did, as the change itself is easy to miss
  const [notice, setNotice] = useState('');
  const [known, setKnown] = useState(p.full);
  if (known !== p.full) {
    setKnown(p.full);
    setNotice(p.full ? t('library.phone.fullOn') : t('library.phone.fullOff'));
  }
  useEffect(() => {
    if (notice === '') return;
    const timer = setTimeout(() => setNotice(''), 1600);
    return () => clearTimeout(timer);
  }, [notice]);

  const percent = p.total > 1 ? Math.round((p.page / (p.total - 1)) * 100) : p.total === 1 ? 100 : 0;
  const count = p.total > 0 ? `${p.page + 1} / ${p.total}` : '';

  return (
    <>
      <header className="ph-top" hidden={!p.shown}>
        <button type="button" className="ph-icon" onClick={p.onBack} aria-label={t('library.back')}>
          <ChevronIcon size={22} className="flip-x" />
        </button>
        <div className="ph-title">
          <strong>{p.chapter}</strong>
          <span>{p.series}</span>
        </div>
        <button
          type="button"
          className="ph-icon"
          onClick={p.onFull}
          aria-pressed={p.full}
          aria-label={p.full ? t('library.phone.exitFull') : t('library.phone.enterFull')}
        >
          {p.full ? <ShrinkIcon size={20} /> : <ExpandIcon size={20} />}
        </button>
      </header>

      <footer className="ph-bottom" hidden={!p.shown}>
        <div className="ph-seek">
          <button type="button" className="ph-icon" disabled={!p.hasPrev} onClick={p.onPrev} aria-label={t('library.reader.prev')}>
            <ChevronIcon size={22} className="flip-x" />
          </button>
          <input
            type="range"
            min={0}
            max={Math.max(0, p.total - 1)}
            value={p.page}
            disabled={p.total < 2}
            aria-label={t('library.phone.seek')}
            aria-valuetext={count}
            onChange={(e) => p.onPage(Number(e.target.value))}
            // the jump stays pinned: letting go of the slider isn't a scroll
            onPointerDown={(e) => e.stopPropagation()}
            onTouchStart={(e) => e.stopPropagation()}
          />
          <button type="button" className="ph-icon" disabled={!p.hasNext} onClick={p.onNext} aria-label={t('library.reader.next')}>
            <ChevronIcon size={22} />
          </button>
        </div>
        <div className="ph-count">{count && `${count} · ${percent}%`}</div>
        <div className="ph-tools">
          <select value={p.chapterPath} aria-label={t('library.reader.chapter')} onChange={(e) => p.onChapter(e.target.value)}>
            {p.chapters.map((c) => (
              <option key={c.path} value={c.path}>
                {c.name}
              </option>
            ))}
          </select>
          {p.tools}
        </div>
      </footer>

      {!p.shown && count && (
        <div className="ph-status">
          <span className="ph-status-chapter">{p.chapter}</span>
          <span>{count}</span>
          <span>{percent}%</span>
          {p.full && <span>{time}</span>}
          {p.full && battery && (
            <span aria-label={t('library.phone.battery', { percent: Math.round(battery.level * 100) })}>
              {battery.charging ? '⚡' : '🔋'}
              {Math.round(battery.level * 100)}%
            </span>
          )}
          {p.full && <ExpandIcon size={11} />}
        </div>
      )}
      <div className="ph-progress" style={{ transform: `scaleX(${percent / 100})` }} />
      {notice && (
        <div className="ph-notice" role="status">
          {notice}
        </div>
      )}
    </>
  );
}
