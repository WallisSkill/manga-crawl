// The intro played once when the app opens, the one WiS TV plays with this app's
// name: a string is plucked and the letters spring up from it, a shine crosses
// them, and the whole fades into the window. A click or a key skips it, and it's
// a short still with prefers-reduced-motion.

const NS = 'http://www.w3.org/2000/svg';
const FONT = "'Segoe UI Variable Display','Segoe UI Variable Text','Segoe UI',system-ui,sans-serif";
const BOLD = 'WiS';
const THIN = 'Manga';

function el<K extends keyof SVGElementTagNameMap>(
  tag: K,
  attrs: Record<string, string | number>,
  parent?: Element,
): SVGElementTagNameMap[K] {
  const node = document.createElementNS(NS, tag);
  for (const [key, value] of Object.entries(attrs)) node.setAttribute(key, String(value));
  parent?.append(node);
  return node;
}

const clamp = (v: number) => Math.max(0, Math.min(1, v));
const easeOut = (p: number) => 1 - Math.pow(1 - p, 3);
const spring = (p: number) => (p >= 1 ? 1 : 1 - Math.exp(-5 * p) * Math.cos(9 * p));

export function playIntro(): void {
  const box = document.createElement('div');
  box.id = 'intro';
  box.setAttribute('aria-hidden', 'true');
  document.body.append(box);

  const W = 800;
  const H = 260;
  const BASE = 150;
  const SIZE = 112;
  const SY = BASE + 38; // under the descender of "g"
  const style = `font-family:${FONT}`;
  const svg = el('svg', { viewBox: `0 0 ${W} ${H}`, width: '100%', height: '100%', preserveAspectRatio: 'xMidYMid meet' }, box);
  const defs = el('defs', {}, svg);
  const filter = el('filter', { id: 'intro-bend', x: '-20%', y: '-60%', width: '140%', height: '220%' }, defs);
  const noise = el('feTurbulence', { type: 'fractalNoise', baseFrequency: '0.012 0.05', numOctaves: 2, seed: 4, result: 'n' }, filter);
  const warp = el('feDisplacementMap', { in: 'SourceGraphic', in2: 'n', scale: 0, xChannelSelector: 'R', yChannelSelector: 'G' }, filter);
  const grad = el('linearGradient', { id: 'intro-fill', gradientUnits: 'userSpaceOnUse' }, defs);
  const stops = ['#ffffff', '#d2d2dc', '#ffffff', '#d2d2dc', '#b9b9c6'].map((color, i) =>
    el('stop', { offset: i === 4 ? 1 : 0, 'stop-color': color }, grad),
  );

  const probe = el('text', { x: 0, y: BASE, 'font-size': SIZE, 'font-weight': 800, style }, svg);
  probe.textContent = BOLD;
  const xs = [...BOLD].map((_, i) => probe.getStartPositionOfChar(i).x);
  const boldWidth = probe.getComputedTextLength();
  probe.textContent = THIN;
  probe.setAttribute('font-weight', '400');
  const thinWidth = probe.getComputedTextLength();
  probe.remove();

  const gap = SIZE * 0.24;
  const total = boldWidth + gap + thinWidth;
  const x0 = (W - total) / 2;
  const span = { x1: x0, y1: BASE - SIZE * 0.75, x2: x0 + boldWidth, y2: BASE };
  for (const [key, value] of Object.entries(span)) grad.setAttribute(key, String(value));

  const scene = el('g', {}, svg);
  const string = el('path', { fill: 'none', stroke: '#ffffff', 'stroke-width': 2.4, 'stroke-linecap': 'round' }, scene);
  const word = el('g', { filter: 'url(#intro-bend)' }, scene);
  const letters = [...BOLD].map((ch, i) => {
    const text = el('text', { x: x0 + xs[i], y: BASE, 'font-size': SIZE, 'font-weight': 800, fill: 'url(#intro-fill)', opacity: 0, style }, word);
    text.textContent = ch;
    return { text, cx: x0 + (xs[i] + (i < xs.length - 1 ? xs[i + 1] : boldWidth)) / 2 };
  });
  const thin = el('text', { x: x0 + boldWidth + gap, y: BASE, 'font-size': SIZE, 'font-weight': 400, fill: '#ffffff', 'fill-opacity': 0.6, opacity: 0, style }, scene);
  thin.textContent = THIN;

  const still = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  const head = still ? 1400 : 0;
  const t0 = performance.now();
  let exitAt = still ? 500 : 2050;
  let exitLen = 550;
  const clock = () => head + performance.now() - t0;
  const skip = () => {
    const t = clock() - head;
    if (t < exitAt) {
      exitAt = t;
      exitLen = 280;
    }
  };
  box.addEventListener('pointerdown', skip);
  window.addEventListener('keydown', skip, true);

  const frame = () => {
    const t = clock();
    const half = (total / 2 + 34) * easeOut(clamp(t / 500)) * (1 - 0.55 * easeOut(clamp((t - 1300) / 500)));
    const amp = 20 * Math.sin(Math.PI * clamp((t - 100) / 1300)) * Math.exp(-Math.max(0, t - 500) / 450);
    let d = '';
    for (let x = W / 2 - half; x <= W / 2 + half + 0.1; x += 5) {
      const u = (x - (W / 2 - half)) / Math.max(1, 2 * half);
      const y = SY + amp * Math.sin(u * Math.PI) * Math.sin(u * 5 * Math.PI - t * 0.014);
      d += `${d ? 'L' : 'M'}${x.toFixed(1)} ${y.toFixed(1)}`;
    }
    string.setAttribute('d', d || `M${W / 2} ${SY}`);
    string.setAttribute('opacity', ((1 - clamp((t - 1500) / 450)) * 0.92).toFixed(3));
    letters.forEach(({ text, cx }, i) => {
      const p = clamp((t - 300 - i * 110) / 750);
      const skew = (1 - spring(p)) * -32 + 7 * Math.sin(Math.PI * clamp((t - 1150 - i * 85) / 380));
      text.setAttribute('opacity', clamp(p * 4).toFixed(3));
      text.setAttribute(
        'transform',
        `translate(${cx} ${SY}) skewX(${skew.toFixed(2)}) scale(1 ${Math.max(0.02, spring(p)).toFixed(3)}) translate(${-cx} ${-SY})`,
      );
    });
    const pt = easeOut(clamp((t - 760) / 600));
    thin.setAttribute('opacity', pt.toFixed(3));
    thin.setAttribute('transform', `translate(${((1 - pt) * 26).toFixed(1)} 0)`);
    warp.setAttribute('scale', (34 * (1 - easeOut(clamp((t - 250) / 1100))) * clamp(t / 250)).toFixed(2));
    noise.setAttribute('baseFrequency', `0.012 ${(0.05 + 0.025 * Math.sin(t / 70)).toFixed(4)}`);
    const shine = -0.3 + 1.6 * clamp((t - 1350) / 650);
    [shine - 0.16, shine, shine + 0.16].forEach((o, i) => stops[i + 1].setAttribute('offset', clamp(o).toFixed(3)));
    const exit = clamp((t - head - exitAt) / exitLen);
    scene.setAttribute(
      'transform',
      `translate(${W / 2} ${H / 2}) scale(${(1 + 0.07 * easeOut(exit)).toFixed(4)}) translate(${-W / 2} ${-H / 2})`,
    );
    box.style.opacity = (1 - easeOut(exit)).toFixed(3);
    if (exit < 1) {
      requestAnimationFrame(frame);
      return;
    }
    window.removeEventListener('keydown', skip, true);
    box.remove();
  };
  requestAnimationFrame(frame);
}
