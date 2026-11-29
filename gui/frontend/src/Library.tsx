// The library: the series of the library's folder (one folder each, see
// gui/library.go), their chapters, and a reader for them. It's the window's
// other place, next to the downloads; the reader covers the whole window. Reading progress is kept in the window's localStorage:
// the last chapter and page of each series, and which chapters were finished.

import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import type { Api } from './api';
import { errorMessage } from './format';
import { BookIcon, ChevronIcon, FolderIcon, GearIcon, RefreshIcon, Spinner, TrashIcon } from './icons';
import { useI18n } from './i18n/react';
import { PhoneControls, usePhone } from './PhoneReader';
import type { Library as LibraryData, LibraryChapter, LibrarySeries, LibraryText } from './types';

type ReadMode = 'scroll' | 'page';
type TextTheme = 'dark' | 'light' | 'sepia';
const TEXT_THEMES: TextTheme[] = ['dark', 'light', 'sepia'];

interface Progress {
  chapter: string;
  page: number;
  at: number;
}

const PROGRESS_KEY = 'library.progress';
const READ_KEY = 'library.read';
const MODE_KEY = 'library.mode';
const WIDTH_KEY = 'library.width';
const FONT_KEY = 'library.font';
const THEME_KEY = 'library.theme';

function loadJSON<T>(key: string, fallback: T): T {
  try {
    const raw = localStorage.getItem(key);
    return raw ? (JSON.parse(raw) as T) : fallback;
  } catch {
    return fallback;
  }
}

function saveJSON(key: string, value: unknown) {
  try {
    localStorage.setItem(key, JSON.stringify(value));
  } catch {
    // a full or disabled storage only loses the progress
  }
}

/** A chapter's file name: what reading is remembered by, so moving the library keeps it */
const fileOf = (path: string) => path.split('/').pop() ?? path;

/** A chapter's name without the series' it starts with, which the page already says */
const shortName = (name: string, series: string) => {
  if (name.toLowerCase().startsWith(`${series.toLowerCase()} `)) return name.slice(series.length + 1);
  // a folder of another name: what comes before "12 - Chapter 12" is the title
  return /^.+? (\d[\d.]* - .+)$/.exec(name)?.[1] ?? name;
};

/** The progress and finished chapters, kept in step with localStorage */
function useReading() {
  const [progress, setProgress] = useState<Record<string, Progress>>(() => loadJSON(PROGRESS_KEY, {}));
  const [read, setRead] = useState<Record<string, boolean>>(() =>
    Object.fromEntries(Object.keys(loadJSON<Record<string, boolean>>(READ_KEY, {})).map((path) => [fileOf(path), true])),
  );
  const remember = useCallback((series: string, chapter: string, page: number) => {
    setProgress((p) => {
      const next = { ...p, [series]: { chapter, page, at: Date.now() } };
      saveJSON(PROGRESS_KEY, next);
      return next;
    });
  }, []);
  const markRead = useCallback((path: string, on: boolean) => {
    const chapter = fileOf(path);
    setRead((r) => {
      if (Boolean(r[chapter]) === on) return r;
      const next = { ...r };
      if (on) next[chapter] = true;
      else delete next[chapter];
      saveJSON(READ_KEY, next);
      return next;
    });
  }, []);
  return { progress, read, remember, markRead };
}

/** A series' cover; a novel has none, so a book stands in when it doesn't load */
function Cover({ src, size, big }: { src: string; size: number; big?: boolean }) {
  const [failed, setFailed] = useState(false);
  // another cover gets its own try
  const [tried, setTried] = useState(src);
  if (tried !== src) {
    setTried(src);
    setFailed(false);
  }
  return (
    <span className={`library-cover${big ? ' big' : ''}`}>
      {src && !failed ? <img src={src} alt="" loading="lazy" onError={() => setFailed(true)} /> : <BookIcon size={size} />}
    </span>
  );
}

/** A series' progress, with the chapter's path as the library lists it now */
function progressIn(s: LibrarySeries, progress: Record<string, Progress>): Progress | undefined {
  const at = (p?: Progress) => {
    const chapter = p && s.chapters.find((c) => fileOf(c.path) === fileOf(p.chapter));
    return p && chapter ? { ...p, chapter: chapter.path } : undefined;
  };
  return at(progress[s.name]) ?? Object.values(progress).map(at).find(Boolean);
}

/** revision changes when a download adds a file, which the list then shows */
export function Library({ api, revision, onShowDownload }: { api: Api; revision: number; onShowDownload: () => void }) {
  const { t } = useI18n();
  const [data, setData] = useState<LibraryData | null>(null);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(true);
  const [seriesName, setSeriesName] = useState<string | null>(null);
  const [reading, setReading] = useState<{ series: string; chapter: string; page: number } | null>(null);
  const [query, setQuery] = useState('');
  const { progress, read, remember, markRead } = useReading();

  const refresh = useCallback(() => {
    setLoading(true);
    setError('');
    api
      .library()
      .then((lib) => setData(lib))
      .catch((e: unknown) => setError(errorMessage(e, t)))
      .finally(() => setLoading(false));
  }, [api, t]);

  useEffect(() => refresh(), [refresh, revision]);
  useEffect(() => api.onLibrary(refresh), [api, refresh]);
  // the reader keeps archives open; closing the library lets their files go
  useEffect(() => () => void api.libraryClose().catch(() => undefined), [api]);

  const series = data?.series.find((s) => s.name === seriesName) ?? null;
  const readingSeries = reading ? data?.series.find((s) => s.name === reading.series) : undefined;

  if (reading && readingSeries) {
    return (
      <Reader
        api={api}
        series={readingSeries}
        chapterPath={reading.chapter}
        startPage={reading.page}
        onOpen={(chapter, page) => setReading({ series: readingSeries.name, chapter, page })}
        onProgress={(chapter, page) => remember(readingSeries.name, chapter, page)}
        onFinished={(chapter) => markRead(chapter, true)}
        onClose={() => {
          setSeriesName(readingSeries.name);
          setReading(null);
        }}
      />
    );
  }

  const open = (s: LibrarySeries, chapter?: LibraryChapter) => {
    const p = progressIn(s, progress);
    if (chapter) {
      setReading({ series: s.name, chapter: chapter.path, page: p?.chapter === chapter.path ? p.page : 0 });
      return;
    }
    const resume = p;
    const first = s.chapters.find((c) => c.readable);
    if (resume) setReading({ series: s.name, chapter: resume.chapter, page: resume.page });
    else if (first) setReading({ series: s.name, chapter: first.path, page: 0 });
  };

  return (
    <main className="library" aria-label={t('library.title')}>
      <header className="library-bar">
        {series ? (
          <button type="button" className="btn ghost library-back" onClick={() => setSeriesName(null)}>
            <ChevronIcon className="flip-x" /> {t('library.back')}
          </button>
        ) : (
          <span className="library-heading">
            <BookIcon size={18} /> {t('library.title')}
          </span>
        )}
        <span className="library-crumb" title={series ? series.name : data?.root}>
          {series ? series.name : data?.root}
        </span>
        {!series && (
          <button
            type="button"
            className="btn small desktop-only"
            onClick={() => {
              api
                .chooseLibraryFolder(t('library.folder.dialogTitle'))
                .then((dir) => dir && refresh())
                .catch((e: unknown) => setError(errorMessage(e, t)));
            }}
          >
            <FolderIcon size={14} /> {t('library.folder.change')}
          </button>
        )}
        {!series && (
          <input
            className="library-search"
            type="search"
            value={query}
            placeholder={t('library.search')}
            aria-label={t('library.search')}
            onChange={(e) => setQuery(e.target.value)}
          />
        )}
        <button type="button" className="btn ghost icon-only" onClick={refresh} title={t('library.refresh')} aria-label={t('library.refresh')}>
          {loading ? <Spinner /> : <RefreshIcon />}
        </button>
      </header>

      {error && <p className="library-error">{error}</p>}

      {series ? (
        <SeriesView
          key={series.chapters[0].path}
          series={series}
          progress={progressIn(series, progress)}
          read={read}
          onRead={(c) => open(series, c)}
          onContinue={() => open(series)}
          onToggleRead={markRead}
          onUpdate={() => api.updateSeries(series.chapters[0].path)}
          onSource={(link) => api.setSeriesSource(series.chapters[0].path, link).then(refresh)}
          onDeleteSeries={() =>
            api.deleteSeries(series.chapters[0].path).then(() => {
              setSeriesName(null);
              refresh();
            })
          }
          onDeleteChapters={(paths) => api.deleteChapters(paths).finally(refresh)}
          onShowDownload={onShowDownload}
          onOpenFolder={() => {
            const first = series.chapters[0];
            if (first) api.openSeriesFolder(first.path).catch((e: unknown) => setError(errorMessage(e, t)));
          }}
        />
      ) : (
        <SeriesGrid
          library={data}
          loading={loading}
          query={query}
          progress={progress}
          read={read}
          onPick={(s) => setSeriesName(s.name)}
        />
      )}
    </main>
  );
}

function SeriesGrid({
  library,
  loading,
  query,
  progress,
  read,
  onPick,
}: {
  library: LibraryData | null;
  loading: boolean;
  query: string;
  progress: Record<string, Progress>;
  read: Record<string, boolean>;
  onPick: (s: LibrarySeries) => void;
}) {
  const { t } = useI18n();
  const shown = useMemo(() => {
    const q = query.trim().toLowerCase();
    const list = library?.series ?? [];
    return q ? list.filter((s) => s.name.toLowerCase().includes(q)) : list;
  }, [library, query]);

  if (!library) return loading ? <div className="library-empty"><Spinner size={20} /></div> : null;
  if (library.series.length === 0) {
    return (
      <div className="library-empty">
        <BookIcon size={40} />
        <p>{t('library.empty')}</p>
      </div>
    );
  }
  return (
    <div className="library-grid">
      {shown.map((s) => {
        const done = s.chapters.filter((c) => read[fileOf(c.path)]).length;
        const p = progressIn(s, progress);
        const current = p ? s.chapters.find((c) => c.path === p.chapter) : undefined;
        return (
          <button type="button" key={s.name} className="library-card" onClick={() => onPick(s)}>
            <Cover src={s.cover} size={32} />
            <span className="library-card-name" title={s.name}>
              {s.name}
            </span>
            <span className="library-card-meta">
              {t('library.chapters', { count: s.chapters.length })}
              {done > 0 && ` · ${t('library.readCount', { count: done })}`}
            </span>
            {current && <span className="library-card-resume">{t('library.resumeAt', { chapter: shortName(current.name, s.name) })}</span>}
          </button>
        );
      })}
    </div>
  );
}

function SeriesView({
  series,
  progress,
  read,
  onRead,
  onContinue,
  onToggleRead,
  onUpdate,
  onSource,
  onShowDownload,
  onOpenFolder,
  onDeleteSeries,
  onDeleteChapters,
}: {
  series: LibrarySeries;
  progress?: Progress;
  read: Record<string, boolean>;
  onRead: (c: LibraryChapter) => void;
  onContinue: () => void;
  onToggleRead: (chapter: string, on: boolean) => void;
  /** Looks for new chapters; resolves with how many there are */
  onUpdate: () => Promise<number>;
  onSource: (link: string) => Promise<void>;
  onShowDownload: () => void;
  onOpenFolder: () => void;
  onDeleteSeries: () => Promise<unknown>;
  /** Deletes the chapters; resolves with how many went */
  onDeleteChapters: (paths: string[]) => Promise<number>;
}) {
  const { t } = useI18n();
  const [newestFirst, setNewestFirst] = useState(true);
  // deleting: the menu, picking chapters, and the question before anything goes
  const [deleteMenu, setDeleteMenu] = useState(false);
  const [picking, setPicking] = useState(false);
  const [picked, setPicked] = useState<Set<string>>(() => new Set());
  const [asking, setAsking] = useState<'series' | 'chapters' | null>(null);
  const [deleting, setDeleting] = useState(false);
  const [settings, setSettings] = useState(false);
  const [link, setLink] = useState(series.source);
  const [busy, setBusy] = useState<'update' | 'source' | ''>('');
  const [result, setResult] = useState<{ text: string; failed?: boolean; list?: boolean } | null>(null);
  const fail = (e: unknown) => setResult({ text: errorMessage(e, t), failed: true });
  const update = () => {
    // without a link there's nothing to look at: the settings ask for it
    if (!series.source) {
      setSettings(true);
      setResult({ text: t('library.update.needsLink') });
      return;
    }
    setBusy('update');
    setResult(null);
    onUpdate()
      .then((count) => {
        if (count > 0) onShowDownload();
        else setResult({ text: t('library.update.upToDate'), list: true });
      })
      .catch(fail)
      .finally(() => setBusy(''));
  };
  const saveSource = () => {
    setBusy('source');
    setResult(null);
    onSource(link)
      .then(() => setResult({ text: t('library.update.saved') }))
      .catch(fail)
      .finally(() => setBusy(''));
  };
  const stopPicking = () => {
    setPicking(false);
    setPicked(new Set());
    setAsking(null);
  };
  const togglePicked = (path: string) =>
    setPicked((p) => {
      const next = new Set(p);
      if (next.has(path)) next.delete(path);
      else next.add(path);
      return next;
    });
  const confirmDelete = () => {
    setDeleting(true);
    setResult(null);
    if (asking === 'series') {
      // the library leaves the series once it's gone
      onDeleteSeries().catch((e: unknown) => {
        fail(e);
        setDeleting(false);
        setAsking(null);
      });
      return;
    }
    onDeleteChapters([...picked])
      .then((count) => {
        stopPicking();
        setResult({ text: t('library.delete.done', { count }) });
      })
      .catch((e: unknown) => {
        fail(e);
        setAsking(null);
      })
      .finally(() => setDeleting(false));
  };
  const confirmButtons = (
    <div>
      <button type="button" className="btn danger" disabled={deleting} onClick={confirmDelete}>
        {deleting ? <Spinner /> : <TrashIcon />} {t('library.delete.confirm')}
      </button>
      <button type="button" className="btn ghost" disabled={deleting} onClick={() => setAsking(null)}>
        {t('library.delete.cancel')}
      </button>
    </div>
  );
  const chapters = newestFirst ? [...series.chapters].reverse() : series.chapters;
  const current = progress ? series.chapters.find((c) => c.path === progress.chapter) : undefined;

  return (
    <div className="library-series">
      <div className="library-series-head">
        <Cover src={series.cover} size={40} big />
        <div className="library-series-info">
          <h2>{series.name}</h2>
          <p>{t('library.chapters', { count: series.chapters.length })}</p>
          <div className="library-actions">
            <button type="button" className="btn primary" onClick={onContinue}>
              <BookIcon />
              <span className="btn-label">
                {current ? t('library.continue', { chapter: shortName(current.name, series.name) }) : t('library.start')}
              </span>
            </button>
            <button type="button" className="btn" disabled={busy !== ''} onClick={update}>
              {busy === 'update' ? <Spinner /> : <RefreshIcon />} <span className="btn-label">{t('library.update.button')}</span>
            </button>
            <button type="button" className="btn ghost" aria-expanded={settings} onClick={() => setSettings((v) => !v)}>
              <GearIcon /> <span className="btn-label">{t('library.update.settings')}</span>
            </button>
            <button type="button" className="btn ghost desktop-only" onClick={onOpenFolder}>
              <FolderIcon /> <span className="btn-label">{t('library.openFolder')}</span>
            </button>
            <button type="button" className="btn ghost" onClick={() => setNewestFirst((v) => !v)}>
              {newestFirst ? t('library.sort.newest') : t('library.sort.oldest')}
            </button>
            <button
              type="button"
              className="btn danger-outline"
              aria-expanded={deleteMenu}
              disabled={deleting}
              onClick={() => {
                setDeleteMenu((v) => !v);
                setAsking(null);
              }}
            >
              <TrashIcon /> <span className="btn-label">{t('library.delete.button')}</span>
            </button>
          </div>
          {deleteMenu && !picking && (
            <div className="library-delete-menu">
              <button
                type="button"
                className="btn"
                onClick={() => {
                  setDeleteMenu(false);
                  setPicking(true);
                }}
              >
                {t('library.delete.chapters')}
              </button>
              <button
                type="button"
                className="btn danger-outline"
                onClick={() => {
                  setDeleteMenu(false);
                  setAsking('series');
                }}
              >
                {t('library.delete.series')}
              </button>
            </div>
          )}
        </div>
      </div>
      {settings && (
        <form
          className="library-source"
          onSubmit={(e) => {
            e.preventDefault();
            saveSource();
          }}
        >
          <label htmlFor="library-source">{t('library.update.link')}</label>
          <div>
            <input
              id="library-source"
              type="url"
              value={link}
              spellCheck={false}
              autoComplete="off"
              onChange={(e) => setLink(e.target.value)}
            />
            <button type="submit" className="btn primary" disabled={busy !== '' || link.trim() === ''}>
              {busy === 'source' && <Spinner />} {t('library.update.save')}
            </button>
          </div>
          <p>{t('library.update.hint')}</p>
        </form>
      )}
      {result && (
        <p className={result.failed ? 'library-error' : 'library-note'} role="status">
          {result.text}{' '}
          {result.list && (
            <button type="button" className="btn small" onClick={onShowDownload}>
              {t('library.update.showList')}
            </button>
          )}
        </p>
      )}
      {asking === 'series' && (
        <div
          className="library-confirm"
          role="alertdialog"
          aria-label={t('library.delete.series')}
          ref={(el) => el?.scrollIntoView({ block: 'nearest' })}
        >
          <p>{t('library.delete.seriesAsk', { name: series.name, count: series.chapters.length })}</p>
          {confirmButtons}
        </div>
      )}
      {picking && (
        <div className="library-pick">
          {asking === 'chapters' ? (
            <div className="library-confirm" role="alertdialog" aria-label={t('library.delete.chapters')}>
              <p>{t('library.delete.ask', { count: picked.size })}</p>
              {confirmButtons}
            </div>
          ) : (
            <span className="library-pick-hint">{t('library.delete.pick')}</span>
          )}
          <div hidden={asking === 'chapters'}>
            <button type="button" className="btn small" onClick={() => setPicked(new Set(series.chapters.map((c) => c.path)))}>
              {t('library.delete.all')}
            </button>
            <button
              type="button"
              className="btn small"
              onClick={() => setPicked(new Set(series.chapters.filter((c) => read[fileOf(c.path)]).map((c) => c.path)))}
            >
              {t('library.delete.read')}
            </button>
            <button type="button" className="btn small" onClick={() => setPicked(new Set())}>
              {t('library.delete.none')}
            </button>
            <button
              type="button"
              className="btn small danger"
              disabled={picked.size === 0 || deleting}
              onClick={() => setAsking('chapters')}
            >
              <TrashIcon size={14} /> {t('library.delete.selected', { count: picked.size })}
            </button>
            <button type="button" className="btn small ghost" disabled={deleting} onClick={stopPicking}>
              {t('library.delete.cancel')}
            </button>
          </div>
        </div>
      )}
      <ul className={`library-chapters${picking ? ' picking' : ''}`}>
        {chapters.map((c) => (
          <li
            key={c.path}
            className={`${read[fileOf(c.path)] ? 'read' : ''}${current?.path === c.path ? ' current' : ''}${picked.has(c.path) ? ' picked' : ''}`}
          >
            <button
              type="button"
              className="library-chapter"
              disabled={!picking && !c.readable}
              aria-pressed={picking ? picked.has(c.path) : undefined}
              onClick={() => (picking ? togglePicked(c.path) : onRead(c))}
            >
              {picking && <input type="checkbox" tabIndex={-1} readOnly checked={picked.has(c.path)} aria-hidden="true" />}
              <span className="library-chapter-name">{shortName(c.name, series.name)}</span>
              {!c.readable && <span className="library-chapter-tag">{t('library.unreadable')}</span>}
              {current?.path === c.path && <span className="library-chapter-tag accent">{t('library.reading')}</span>}
            </button>
            {c.readable && !picking && (
              <button
                type="button"
                className="btn ghost small"
                onClick={() => onToggleRead(c.path, !read[fileOf(c.path)])}
                title={read[fileOf(c.path)] ? t('library.markUnread') : t('library.markRead')}
              >
                {read[fileOf(c.path)] ? t('library.markUnread') : t('library.markRead')}
              </button>
            )}
          </li>
        ))}
      </ul>
    </div>
  );
}

function Reader({
  api,
  series,
  chapterPath,
  startPage,
  onOpen,
  onProgress,
  onFinished,
  onClose,
}: {
  api: Api;
  series: LibrarySeries;
  chapterPath: string;
  startPage: number;
  onOpen: (chapter: string, page: number) => void;
  onProgress: (chapter: string, page: number) => void;
  onFinished: (chapter: string) => void;
  onClose: () => void;
}) {
  const { t } = useI18n();
  const [pages, setPages] = useState<string[] | null>(null);
  const [error, setError] = useState('');
  const [page, setPage] = useState(startPage);
  // a novel's sections; its paragraphs then stand for the pages, always as a strip
  const [text, setText] = useState<LibraryText[] | null>(null);
  const [pickedMode, setMode] = useState<ReadMode>(() => loadJSON<ReadMode>(MODE_KEY, 'scroll'));
  const mode: ReadMode = text ? 'scroll' : pickedMode;
  const [font, setFont] = useState(() => loadJSON<number>(FONT_KEY, 19));
  const [theme, setTheme] = useState<TextTheme>(() => loadJSON<TextTheme>(THEME_KEY, 'dark'));
  const [width, setWidth] = useState(() => loadJSON<number>(WIDTH_KEY, 800));
  const [full, setFull] = useState(false);
  const phone = usePhone();
  // the phone's overlays: a tap on the pages shows or hides them
  const [controls, setControls] = useState(true);
  // a second tap meant for the full screen button must not close the reader
  const toggledAt = useRef(0);
  const toggleFull = useCallback(() => {
    toggledAt.current = Date.now();
    setFull((v) => !v);
  }, []);
  const close = useCallback(() => {
    if (Date.now() - toggledAt.current > 500) onClose();
  }, [onClose]);
  const scroller = useRef<HTMLDivElement>(null);
  const restored = useRef(false);
  // a finger on the pages, as against a jump made by the slider
  const dragging = useRef(false);
  // the callbacks change on every render of the library, the effects below must not
  const report = useRef({ onProgress, onFinished });
  report.current = { onProgress, onFinished };

  const readable = series.chapters.filter((c) => c.readable);
  const index = readable.findIndex((c) => c.path === chapterPath);
  const chapter = readable[index];
  const prev = index > 0 ? readable[index - 1] : undefined;
  const next = index >= 0 && index < readable.length - 1 ? readable[index + 1] : undefined;

  useEffect(() => {
    let alive = true;
    setPages(null);
    setText(null);
    setError('');
    setPage(startPage);
    restored.current = false;
    const open = async () => {
      const images = chapterPath.endsWith('.txt') ? [] : await api.libraryPages(chapterPath);
      if (images.length > 0 || !/\.(txt|epub)$/i.test(chapterPath)) {
        if (alive) setPages(images);
        return;
      }
      const sections = await api.libraryText(chapterPath);
      if (!alive) return;
      setText(sections);
      setPages(sections.flatMap((s) => [s.title, ...s.paragraphs]));
    };
    open().catch((e: unknown) => alive && setError(errorMessage(e, t)));
    return () => {
      alive = false;
    };
    // startPage only matters when a chapter opens
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [api, chapterPath]);

  useEffect(() => saveJSON(MODE_KEY, pickedMode), [pickedMode]);
  useEffect(() => saveJSON(FONT_KEY, font), [font]);
  useEffect(() => saveJSON(THEME_KEY, theme), [theme]);
  // full screen follows the toggle, and always ends with the reader
  useEffect(() => {
    api.setFullscreen(full);
  }, [api, full]);
  useEffect(() => () => api.setFullscreen(false), [api]);
  useEffect(() => saveJSON(WIDTH_KEY, width), [width]);

  // back to the saved page once the pages are laid out. It stays pinned there while
  // images load around it and move it, until the reader scrolls for themselves
  const pin = useRef(-1);
  const holdPin = useCallback(() => {
    if (pin.current >= 0) scroller.current?.querySelectorAll<HTMLElement>('.reader-page')[pin.current]?.scrollIntoView();
  }, []);
  useEffect(() => {
    if (!pages || restored.current) return;
    restored.current = true;
    pin.current = mode === 'scroll' && startPage > 0 ? startPage : -1;
    // the scroller is the last chapter's, so a chapter opened at its start goes there
    if (pin.current < 0) scroller.current?.scrollTo(0, 0);
    holdPin();
  }, [pages, mode, startPage, holdPin]);
  useEffect(() => {
    const release = () => {
      pin.current = -1;
    };
    const events = ['wheel', 'pointerdown', 'touchstart', 'keydown'];
    events.forEach((e) => window.addEventListener(e, release, { passive: true }));
    return () => events.forEach((e) => window.removeEventListener(e, release));
  }, []);

  // the page in view, in scroll mode: the last one whose top has passed a third of the screen
  useEffect(() => {
    if (mode !== 'scroll' || !pages || !scroller.current) return;
    const root = scroller.current;
    let last = root.scrollTop;
    const onScroll = () => {
      if (pin.current >= 0) return;
      // reading on hides the phone's overlays
      if (root.scrollTop - last > 24 && dragging.current) setControls(false);
      last = root.scrollTop;
      const imgs = root.querySelectorAll<HTMLElement>('.reader-page');
      const line = root.getBoundingClientRect().top + root.clientHeight / 3;
      // they're in order, and a novel has thousands: search by halves
      let current = 0;
      for (let lo = 0, hi = imgs.length - 1; lo <= hi; ) {
        const mid = (lo + hi) >> 1;
        if (imgs[mid].getBoundingClientRect().top <= line) {
          current = mid;
          lo = mid + 1;
        } else hi = mid - 1;
      }
      setPage(current);
      if (root.scrollTop + root.clientHeight >= root.scrollHeight - 4) setPage(pages.length - 1);
    };
    root.addEventListener('scroll', onScroll, { passive: true });
    return () => root.removeEventListener('scroll', onScroll);
  }, [mode, pages]);

  useEffect(() => {
    if (!pages) return;
    report.current.onProgress(chapterPath, page);
    if (page >= pages.length - 1) report.current.onFinished(chapterPath);
  }, [page, pages, chapterPath]);

  const goto = useCallback(
    (n: number) => {
      if (!pages) return;
      if (n >= pages.length) {
        if (next) onOpen(next.path, 0);
        return;
      }
      if (n < 0) {
        if (prev) onOpen(prev.path, 0);
        return;
      }
      dragging.current = false;
      setPage(n);
      // pinned, as the images it jumps over load and move it
      if (mode === 'scroll') {
        pin.current = n;
        holdPin();
      }
      else scroller.current?.scrollTo(0, 0);
    },
    [pages, next, prev, mode, onOpen, holdPin],
  );

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.target instanceof HTMLInputElement || e.target instanceof HTMLSelectElement) return;
      if (e.key === 'F11' || e.key === 'f' || e.key === 'F') {
        e.preventDefault();
        setFull((v) => !v);
      } else if (e.key === 'Escape') {
        if (full) setFull(false);
        else onClose();
      } else if (mode === 'page' && (e.key === 'ArrowRight' || e.key === 'ArrowDown' || e.key === ' ')) {
        e.preventDefault();
        goto(page + 1);
      } else if (mode === 'page' && (e.key === 'ArrowLeft' || e.key === 'ArrowUp')) {
        e.preventDefault();
        goto(page - 1);
      } else if (mode === 'scroll' && e.key === 'ArrowRight' && next) onOpen(next.path, 0);
      else if (mode === 'scroll' && e.key === 'ArrowLeft' && prev) onOpen(prev.path, 0);
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [mode, page, goto, next, prev, onOpen, onClose, full]);

  const total = pages?.length ?? 0;

  // what depends on what is read: the text's look, or how the pages turn
  const tools = text ? (
          <>
            <button
              type="button"
              className="btn ghost small"
              onClick={() => setTheme((v) => TEXT_THEMES[(TEXT_THEMES.indexOf(v) + 1) % TEXT_THEMES.length])}
              title={t('library.reader.themeHint')}
            >
              {theme === 'dark' ? t('library.reader.theme.dark') : theme === 'light' ? t('library.reader.theme.light') : t('library.reader.theme.sepia')}
            </button>
            <button type="button" className="btn ghost small" onClick={() => setFont((f) => Math.max(12, f - 1))} aria-label={t('library.reader.smaller')} title={t('library.reader.smaller')}>
              A−
            </button>
            <button type="button" className="btn ghost small" onClick={() => setFont((f) => Math.min(40, f + 1))} aria-label={t('library.reader.larger')} title={t('library.reader.larger')}>
              A+
            </button>
          </>
        ) : (
          <button
            type="button"
            className="btn ghost small"
            onClick={() => setMode((m) => (m === 'scroll' ? 'page' : 'scroll'))}
            title={t('library.reader.modeHint')}
          >
            {mode === 'scroll' ? t('library.reader.scroll') : t('library.reader.paged')}
          </button>
        );

  return (
    <div className={`reader${full ? ' full' : ''}${phone ? ' phone' : ''}${text ? ` text ${theme}` : ''}`} role="dialog" aria-modal="true" aria-label={chapter?.name ?? series.name}>
      {phone && (
        <PhoneControls
          series={series.name}
          chapter={shortName(chapter?.name ?? '', series.name)}
          chapterPath={chapterPath}
          chapters={readable.map((c) => ({ path: c.path, name: shortName(c.name, series.name) }))}
          page={page}
          total={total}
          full={full}
          shown={controls}
          hasPrev={prev !== undefined}
          hasNext={next !== undefined}
          onBack={close}
          onFull={toggleFull}
          onPrev={() => prev && onOpen(prev.path, 0)}
          onNext={() => next && onOpen(next.path, 0)}
          onChapter={(path) => onOpen(path, 0)}
          onPage={goto}
          tools={tools}
        />
      )}
      {!phone && (
      <header className="reader-bar">
        <button type="button" className="btn ghost" onClick={onClose}>
          <ChevronIcon className="flip-x" /> {t('library.back')}
        </button>
        <span className="reader-title" title={`${series.name} · ${chapter?.name ?? ''}`}>
          <strong>{series.name}</strong> · {chapter?.name}
        </span>
        <select
          className="reader-select"
          value={chapterPath}
          aria-label={t('library.reader.chapter')}
          onChange={(e) => onOpen(e.target.value, 0)}
        >
          {readable.map((c) => (
            <option key={c.path} value={c.path}>
              {shortName(c.name, series.name)}
            </option>
          ))}
        </select>
        <button type="button" className="btn ghost small" disabled={!prev} onClick={() => prev && onOpen(prev.path, 0)}>
          {t('library.reader.prev')}
        </button>
        <button type="button" className="btn ghost small" disabled={!next} onClick={() => next && onOpen(next.path, 0)}>
          {t('library.reader.next')}
        </button>
        <span className="reader-sep" />
        {tools}
        <button type="button" className="btn ghost small" onClick={() => setWidth((w) => Math.max(400, w - 100))} aria-label={t('library.reader.narrower')} title={t('library.reader.narrower')}>
          −
        </button>
        <button type="button" className="btn ghost small" onClick={() => setWidth((w) => Math.min(2000, w + 100))} aria-label={t('library.reader.wider')} title={t('library.reader.wider')}>
          +
        </button>
        <button
          type="button"
          className="btn ghost small"
          onClick={toggleFull}
          title={full ? t('library.reader.exitFullscreen') : t('library.reader.fullscreen')}
        >
          {full ? t('library.reader.exitFullscreen') : t('library.reader.fullscreen')}
        </button>
        <span className="reader-count">{total > 0 ? `${page + 1} / ${total}` : ''}</span>
      </header>
      )}
      {full && !phone && total > 0 && <span className="reader-float-count">{`${page + 1} / ${total}`}</span>}

      <div
        className="reader-body"
        ref={scroller}
        onClick={(e) => {
          if (phone && mode === 'scroll' && !(e.target as HTMLElement).closest('button')) setControls((v) => !v);
        }}
        onTouchStart={() => (dragging.current = true)}
        onWheel={() => (dragging.current = true)}
      >
        {error && <p className="library-error">{error}</p>}
        {!pages && !error && (
          <div className="library-empty">
            <Spinner size={20} />
          </div>
        )}
        {pages && text && (
          <div className="reader-text" style={{ maxWidth: phone ? undefined : width, fontSize: font }}>
            {text.map((s, i) => (
              <section key={i}>
                <h2 className="reader-page">{s.title}</h2>
                {s.paragraphs.map((p, j) => (
                  <p key={j} className="reader-page">
                    {p}
                  </p>
                ))}
              </section>
            ))}
            <ChapterEnd series={series.name} next={next} onNext={() => next && onOpen(next.path, 0)} onBack={onClose} />
          </div>
        )}
        {pages && !text && mode === 'scroll' && (
          <div className="reader-strip" style={{ maxWidth: phone ? undefined : width }}>
            {pages.map((src, i) => (
              <img key={src} className="reader-page" src={src} alt={t('library.reader.page', { n: i + 1 })} loading={Math.abs(i - startPage) < 4 ? 'eager' : 'lazy'} onLoad={holdPin} />
            ))}
            <ChapterEnd series={series.name} next={next} onNext={() => next && onOpen(next.path, 0)} onBack={onClose} />
          </div>
        )}
        {pages && mode === 'page' && (
          <div className="reader-single" style={{ maxWidth: phone ? undefined : width }}>
            <img
              className="reader-page"
              src={pages[Math.min(page, total - 1)]}
              alt={t('library.reader.page', { n: page + 1 })}
              onClick={(e) => {
                const rect = (e.target as HTMLElement).getBoundingClientRect();
                const x = (e.clientX - rect.left) / rect.width;
                // a phone's middle third is for the overlays
                if (phone && x > 1 / 3 && x < 2 / 3) setControls((v) => !v);
                else goto(x < 1 / 3 ? page - 1 : page + 1);
              }}
            />
            {/* the next page loads while this one is read */}
            {page + 1 < total && <link rel="prefetch" href={pages[page + 1]} />}
            {page === total - 1 && <ChapterEnd series={series.name} next={next} onNext={() => next && onOpen(next.path, 0)} onBack={onClose} />}
          </div>
        )}
      </div>
    </div>
  );
}

function ChapterEnd({
  series,
  next,
  onNext,
  onBack,
}: {
  series: string;
  next?: LibraryChapter;
  onNext: () => void; onBack: () => void }) {
  const { t } = useI18n();
  return (
    <div className="reader-end">
      <p>{t('library.reader.end')}</p>
      {next ? (
        <button type="button" className="btn primary big" onClick={onNext}>
          <span className="btn-label">{t('library.reader.nextNamed', { chapter: shortName(next.name, series) })}</span> <ChevronIcon />
        </button>
      ) : (
        <>
          <p className="reader-end-hint">{t('library.reader.last')}</p>
          <button type="button" className="btn big" onClick={onBack}>
            {t('library.back')}
          </button>
        </>
      )}
    </div>
  );
}
