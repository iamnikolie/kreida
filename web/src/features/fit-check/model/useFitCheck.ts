import { useEffect, useRef } from 'react';
import { useReactFlow, useStoreApi } from '@xyflow/react';
import { boundsOf, visibleAt, type Board, type Rect } from '@entities/board';
import { useMode } from '@shared/lib';

/** How far text may outgrow its box before it counts as clipped: subpixel rounding and font hinting, never a hidden letter. */
export const SLACK = 4;

/** What one card shows badly: text clipped by `clip` px, a picture that is not there (`image`: why). */
export interface CardFault { clip?: number; image?: string }

/** A card that shows badly; `step` (1-based) names the step that brings it in, for a card only some step shows. */
export interface FitProblem extends CardFault { card: string; title: string; step: number | null }

/** A step the view fits only by shrinking its cards to `scale`, where their 13 px text shows at `text` px; `step` is 1-based. */
export interface SmallStep { step: number; title: string; scale: number; text: number }

// What the desktop fit of a step keeps (fit-view's FIT and useStepFit): 48 px each side and 130 px on top for the title,
// at most 1.3 and at least the canvas's 0.1. Card text (`.card .d`) is 13 px at scale 1.
const PAD = { x: 96, y: 178 }, ZOOM = { min: 0.1, max: 1.3 }, TEXT = 13;

/** Below this a step is too small to read: card text under 9 px on a 1920x1200 slide, the common floor for legible screen text. */
export const MIN_SCALE = 9 / TEXT;

/** The scale the desktop fit shows `box` at in a view of `size`. */
export function fitScale(box: Rect, size: { width: number; height: number }): number {
  const fit = Math.min((size.width - PAD.x) / Math.max(box.width, 1), (size.height - PAD.y) / Math.max(box.height, 1));
  return Math.min(ZOOM.max, Math.max(ZOOM.min, fit));
}

/** The step (0-based `view`) as a SmallStep when the fit shrinks it below MIN_SCALE, else null. */
export function smallStep(board: Board, view: number, box: Rect | null, size: { width: number; height: number }): SmallStep | null {
  if (!box) return null;
  const scale = fitScale(box, size);
  if (scale >= MIN_SCALE) return null;
  return { step: view + 1, title: board.steps[view]?.title ?? '', scale: Math.round(scale * 100) / 100, text: Math.round(scale * TEXT * 10) / 10 };
}

// Parts of a card that sit over its edge on purpose or hold no text.
const SKIP = '.react-flow__handle, .badge, .rough, svg, img, .cimg';

/**
 * Measures the cards on the page that `on` lets through. A card's text is clipped when an element in it scrolls past its
 * box by more than SLACK px (the card itself only downwards: a badge sits over its corner); a picture is missing when the
 * board says why or the browser could not draw it. Sizes are layout pixels, so the zoom of the view does not matter.
 */
export function measureCards(root: ParentNode, board: Board, on: (id: string) => boolean): Map<string, CardFault> {
  const out = new Map<string, CardFault>();
  for (const node of root.querySelectorAll<HTMLElement>('.react-flow__node[data-id]')) {
    const id = node.dataset.id!, card = node.querySelector<HTMLElement>('.card');
    if (!card || !on(id)) continue;
    const fault: CardFault = {};
    let clip = card.scrollHeight - card.clientHeight;
    for (const el of card.querySelectorAll<HTMLElement>('*')) {
      if (el.closest(SKIP) || (!el.clientWidth && !el.clientHeight)) continue;
      clip = Math.max(clip, el.scrollWidth - el.clientWidth, el.scrollHeight - el.clientHeight);
    }
    if (clip > SLACK) fault.clip = clip;
    const image = board.nodes.find(n => n.id === id)?.image;
    const img = card.querySelector<HTMLImageElement>('img.cimg');
    if (image?.error) fault.image = image.error;
    else if (image && (!img || (img.complete && !img.naturalWidth))) fault.image = 'not-loaded';
    if (fault.clip || fault.image) out.set(id, fault);
  }
  return out;
}

const pause = (ms: number) => new Promise(r => setTimeout(r, ms));

/**
 * Waits until the page holds `cards` card nodes, the fonts are in and every picture has loaded or failed, at most 3 s
 * each. It reads the DOM rather than waiting for React Flow to measure the cards: under `--dump-dom` Chrome may draw no
 * frame at all, and the measuring runs on frames. Sizes read from the DOM lay the page out by themselves.
 */
async function settled(cards: number) {
  for (let t = 0; t < 30 && document.querySelectorAll('.react-flow__node[data-id]').length < cards; t++) await pause(100);
  await document.fonts.ready;
  for (let t = 0; t < 30 && [...document.querySelectorAll<HTMLImageElement>('img.cimg')].some(i => !i.complete); t++) await pause(100);
}

/**
 * `?check` (kreida check): once the board is laid out into `cards` nodes, shows the whole board and then each of its `steps:` in turn,
 * measures the cards each view shows, notes each step whose fit shrinks its cards below MIN_SCALE, and writes what it found into the page as JSON (`script#kreida-check`), where
 * `chrome --dump-dom` hands it to the command. A card some step brings in is named with the first step it shows badly in.
 */
export function useFitCheck(board: Board | undefined, cards: number, goTo: (step: number | null) => void) {
  const { query } = useMode();
  const flow = useReactFlow();
  const store = useStoreApi();
  const done = useRef(false);
  useEffect(() => {
    if (!query.has('check') || !board || !cards || done.current) return;
    done.current = true;
    void (async () => {
      // a card no step brings in shows from the start: it is named without a step
      const steps = board.steps, always = visibleAt(board, steps, -1);
      const found = new Map<string, FitProblem>();
      const small: SmallStep[] = [];
      const views: (number | null)[] = [null, ...steps.map((_, i) => i)];
      for (const view of views) {
        goTo(view);
        await pause(80);
        await settled(cards);
        const on = view == null ? () => true : visibleAt(board, steps, view);
        const faults = measureCards(document, board, on);
        if (view != null) {
          // the size the cards take comes from the layout, so it is the same whether or not the page drew a frame
          const { width, height } = store.getState();
          const s = smallStep(board, view, boundsOf(flow.getNodes(), on), { width: width || innerWidth, height: height || innerHeight });
          if (s) small.push(s);
        }
        for (const [card, f] of faults) {
          const was = found.get(card);
          const step = always(card) || view == null ? null : view + 1;
          const clip = Math.max(was?.clip ?? 0, f.clip ?? 0) || undefined;
          found.set(card, {
            card, title: board.nodes.find(n => n.id === card)?.title ?? '', step: was?.step ?? step,
            ...(clip ? { clip } : {}), ...((was?.image ?? f.image) ? { image: was?.image ?? f.image } : {}),
          });
        }
      }
      const el = document.createElement('script');
      el.type = 'application/json';
      el.id = 'kreida-check';
      el.textContent = JSON.stringify({ views: views.length, problems: [...found.values()], small }).replace(/</g, '\\u003c');
      document.body.append(el);
    })();
  }, [query, board, cards, goTo, flow, store]);
}
