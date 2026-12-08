// On a phone a step wider than the screen sits at the left and runs off the right side (stepViewport), so a group's
// label centred over the whole group was cut at the right edge or left the screen (T-1128). On a phone the label goes
// on one line over the part of the group on the screen, and hides when that part cannot hold it.
import { describe, expect, it } from 'vitest';
import fs from 'node:fs';
import path from 'node:path';
import { countsTop, labelPlace, LABEL_EDGE, LABEL_LINE, LABEL_TOP, WRAP_LINES, type LabelSize } from '@entities/group';
import { COUNTS_LINE } from '../src/entities/board/lib/counts';
import { stepViewport, PHONE_PAD } from '@features/fit-view/lib/phone';

const view = 393; // iPhone 15, portrait
const side = { left: LABEL_EDGE, right: LABEL_EDGE };
/** A label `line` px wide on one line whose longest word is `word` px (by default up to 90 px, as 'СОГЛАСОВАНИЕ'). */
const sz = (line: number, word = Math.min(line, 90)): LabelSize => ({ line, word });

/** Where the label's own box lands on the screen, in screen px, or null when it is hidden. */
function labelBox(x: number, width: number, t: [number, number, number], size: LabelSize, s = side) {
  const label = size.line, p = labelPlace(width, x, t, view, size, s), screen = (gx: number) => (x + gx) * t[2] + t[0];
  if (p?.mode === 'hide') return null;
  if (p?.mode === 'wrap') return { from: screen(p.left), to: screen(width - p.right) };
  if (p?.mode === 'line') return { from: screen(p.at - label / 2), to: screen(p.at + label / 2) };
  // as off a phone: centred over the whole group, wrapped inside it when wider
  return label <= width ? { from: screen(width / 2 - label / 2), to: screen(width / 2 + label / 2) } : { from: screen(0), to: screen(width) };
}

const onScreen = (x: number, width: number, t: [number, number, number]) => (x + width) * t[2] + t[0] > 0 && x * t[2] + t[0] < view;

describe('a group label on a phone', () => {
  it('never runs past the screen for any group on it, however little of the group shows', () => {
    for (const zoom of [0.7, 0.85, 1, 1.3])
      for (const width of [120, 300, 640])
        for (const size of [40, 93, 180, 260, 500, 900].flatMap(l => [sz(l), sz(l, l)]))
          for (let left = -width * zoom; left < view; left += 3) { // the group's left edge on the screen, px by px
            const t: [number, number, number] = [left, 64, zoom];
            const box = labelBox(0, width, t, size), p = labelPlace(width, 0, t, view, size);
            // a cut group's label wraps only where its longest word fits (a whole group breaks a longer word, overflow-wrap)
            if (p?.mode === 'wrap' && (p.left > 0 || p.right > 0)) expect((width - p.right - p.left) * zoom, 'a wrapped label holds its longest word').toBeGreaterThanOrEqual(size.word * zoom - 0.01);
            if (!box || !onScreen(0, width, t)) continue;
            expect(box.from, `zoom ${zoom} width ${width} label ${size.line}/${size.word} left ${left}`).toBeGreaterThanOrEqual(LABEL_EDGE - 0.01);
            expect(box.to, `zoom ${zoom} width ${width} label ${size.line}/${size.word} left ${left}`).toBeLessThanOrEqual(view - LABEL_EDGE + 0.01);
          }
  });

  it('stays over its own group when part of the group is cut', () => {
    for (let left = -280; left < view; left += 3) {
      const t: [number, number, number] = [left, 64, 1], p = labelPlace(300, 0, t, view, sz(93));
      if (p?.mode !== 'line') continue;
      expect(p.at - 93 / 2).toBeGreaterThanOrEqual(-0.01);
      expect(p.at + 93 / 2).toBeLessThanOrEqual(300.01);
    }
  });

  it('hides when only a sliver of the group shows (its left edge near the right side of the screen)', () => {
    // a step framed by stepViewport at STEP_FLOOR: a group starting about 350 px across shows ~27 px, under a 93 px label
    const step = { x: 0, y: 0, width: 5 * 340 - 40, height: 400 };
    const vp = stepViewport(step, { width: view, height: 852 }, PHONE_PAD);
    const x = (350 - vp.x) / vp.zoom;
    expect(labelPlace(300, x, [vp.x, vp.y, vp.zoom], view, sz(93))).toEqual({ mode: 'hide' });
  });

  it('centres on the visible part of a group cut at the right edge', () => {
    const p = labelPlace(600, 0, [16, 64, 1], view, sz(93));
    expect(p).toEqual({ mode: 'line', at: (view - 2 * LABEL_EDGE) / 2 });
  });

  it('keeps a group that fits the screen centred over the whole of it', () => {
    expect(labelPlace(300, 0, [40, 64, 1], view, sz(93))).toBeNull();
  });

  it('moves the label of a narrow group at the screen side in from that side', () => {
    const box = labelBox(0, 60, [20, 64, 1], sz(120))!; // a 60 px group 20 px from the left, its label twice as wide
    expect(box.from).toBeGreaterThanOrEqual(LABEL_EDGE);
  });

  it('keeps clear of the safe-area insets as the board does', () => {
    const wide = { left: LABEL_EDGE + 47, right: LABEL_EDGE + 47 };
    const box = labelBox(0, 1000, [-100, 64, 1], sz(93), wide)!;
    expect(box.from).toBeGreaterThanOrEqual(wide.left - 0.01);
    expect(box.to).toBeLessThanOrEqual(view - wide.right + 0.01);
  });

  it('wraps a label longer than the screen inside it, as off a phone', () => {
    // 'Контроль качества и согласование результатов проверки данных' at 11.5 px uppercase is ~495 px on one line
    const long = 495;
    expect(labelPlace(300, 0, [40, 64, 1], view, sz(long))).toEqual({ mode: 'wrap', left: 0, right: 0 }); // wraps over the whole group
    const box = labelBox(0, 300, [40, 64, 1], sz(long))!;
    expect(box).toEqual({ from: 40, to: 340 });
    const cut = labelPlace(1000, 0, [16, 64, 1], view, sz(long)); // a group running off the right side
    expect(cut).toEqual({ mode: 'wrap', left: 0, right: 1000 - (view - 2 * LABEL_EDGE) });
    const cutBox = labelBox(0, 1000, [16, 64, 1], sz(long))!;
    expect(cutBox.from).toBeGreaterThanOrEqual(LABEL_EDGE);
    expect(cutBox.to).toBeLessThanOrEqual(view - LABEL_EDGE);
  });

  it('wraps a label longer than the screen inside a visible part narrower than it but wider than its longest word', () => {
    // a 1000 px group from 250 px across: 127 px show, the label is 495 px on one line, its longest word 90 px
    expect(labelPlace(1000, 0, [250, 64, 1], view, sz(495))).toEqual({ mode: 'wrap', left: 0, right: 1000 - 127 });
  });

  it('hides a label only when the visible part is narrower than its longest word', () => {
    expect(labelPlace(1000, 0, [300, 64, 1], view, sz(495, 90))).toEqual({ mode: 'hide' }); // 77 px show
    expect(labelPlace(1000, 0, [300, 64, 1], view, sz(495, 70))).toEqual({ mode: 'wrap', left: 0, right: 1000 - 77 });
  });

  it('wraps the long label of a small group that shows almost whole', () => {
    // a 160 px group whose right edge pokes 2 px into the screen's side room
    const t: [number, number, number] = [view - LABEL_EDGE - 158, 64, 1];
    expect(labelPlace(160, 0, t, view, sz(495))).toEqual({ mode: 'wrap', left: 0, right: 2 });
  });

  it('a wrapped label and the counts line under it stay in the room the layout keeps above the cards', () => {
    const bottom = LABEL_TOP + WRAP_LINES * LABEL_LINE, header = 48; // layout.ts: elk.padding top 48, + COUNTS_LINE with counts
    expect(bottom).toBeLessThanOrEqual(header);
    expect(countsTop(bottom)).toBeGreaterThanOrEqual(bottom); // the counts line starts under the label's last line
    expect(countsTop(bottom) + LABEL_LINE).toBeLessThanOrEqual(header + COUNTS_LINE);
    expect(countsTop(LABEL_TOP + LABEL_LINE)).toBe(33); // a one-line label keeps the counts line where zone.css puts it
  });

  it('zone.css clamps a wrapped label to WRAP_LINES lines of LABEL_LINE px and keeps its counts on one line', () => {
    const css = fs.readFileSync(path.resolve(__dirname, '../src/entities/group/ui/zone.css'), 'utf8').replace(/\s+/g, ' ');
    expect(css).toContain(`.zone .zl.wrap { line-height: ${LABEL_LINE}px;`);
    expect(css).toContain(`-webkit-line-clamp: ${WRAP_LINES}; line-clamp: ${WRAP_LINES};`);
    expect(css).toContain('.zone .zc.wrap { white-space: nowrap;');
    expect(css).toContain(`.zone .zl { position: absolute; top: ${LABEL_TOP}px;`);
  });

  // A guard on the wiring, not a layout test: the label, the folding header and the counts line all take the place,
  // and the counts line goes under a wrapped label.
  it('Zone places the label, the folding header and the counts line', () => {
    const zone = fs.readFileSync(path.resolve(__dirname, '../src/entities/group/ui/Zone.tsx'), 'utf8');
    expect(zone.match(/className=\{?[`"]z[lc][^>]*style=\{place\}/g)?.length).toBe(2);
    expect(zone).toContain("overflowWrap: 'normal' });"); // the longest word is read without overflow-wrap: anywhere
    expect(zone).toMatch(/className=\{`zc[^>]*style=\{zcTop == null \? place : \{ \.\.\.place, top: zcTop \}\}/);
  });
});
