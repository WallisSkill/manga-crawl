// The app's brand, in the style of WiS TV: the icon, and the "WiS Manga" lettering.

import { useEffect, useRef, useState } from 'react';
import { celebrating, celebratesOnOpen, type Expression } from './expression';
import type { State } from './types';

/** The app's icon. It's decorative: the text beside it names the app. */
export function Mascot({ expression, size, flip }: { expression: Expression; size: number; flip?: string }) {
  return (
    <span className="mascot" data-flip={flip}>
      {/* keyed by expression, so a change plays the entrance again */}
      <img key={expression} className="mascot-face" src="/icon.png" width={size} height={size} alt="" aria-hidden="true" />
    </span>
  );
}

/** The lettering; flip marks it for the simple view's glide (flip.ts), busy makes it shine as a loader */
export function Wordmark({ flip, busy }: { flip?: string; busy?: boolean }) {
  return (
    <span className={`brand-name${busy ? ' busy' : ''}`} data-flip={flip} role="img" aria-label="WiSManga">
      <span className="brand-w">WiS</span>
      <span className="brand-thin">Manga</span>
    </span>
  );
}

/**
 * The header mascot's expression for the window's state. It's Happy from the
 * end of a run that saved everything, until the next load or download starts.
 */
export function useExpression(state: Pick<State, 'loading' | 'running' | 'summary'>): Expression {
  const [on, setOn] = useState(() => celebratesOnOpen(state));
  const wasRunning = useRef(state.running);
  useEffect(() => {
    const was = wasRunning.current;
    wasRunning.current = state.running;
    setOn((current) => celebrating(current, was, state));
  }, [state]);

  return on ? 'happy' : 'soft';
}
