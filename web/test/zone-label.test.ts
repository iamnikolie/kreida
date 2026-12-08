// On a phone a step wider than the screen sits at the left and runs off the right side (stepViewport), so a group's
// label centred over the whole group was cut at the right edge or left the screen (T-1128). On a phone the label goes
// on one line over the part of the group on the screen, and hides when that part cannot hold it.
import { describe, expect, it } from 'vitest';
import fs from 'node:fs';
import path from 'node:path';
import { labelPlace, LABEL_EDGE } from '@entities/group';
import { stepViewport, PHONE_PAD } from '@features/fit-view/lib/phone';

const view = 393; // iPhone 15, portrait
const side = { left: LABEL_EDGE, right: LABEL_EDGE };

/** Where the label's own box lands on the screen, in screen px, or null when it is hidden. */
function labelBox(x: number, width: number, t: [number, number, number], label: number, s = side) {
  const p = labelPlace(width, x, t, view, label, s);
  if (p.hide) return null;
  return { from: (x + p.at - label / 2) * t[2] + t[0], to: (x + p.at + label / 2) * t[2] + t[0] };
}

const onScreen = (x: number, width: number, t: [number, number, number]) => (x + width) * t[2] + t[0] > 0 && x * t[2] + t[0] < view;

describe('a group label on a phone', () => {
  it('never runs past the screen for any group on it, however little of the group shows', () => {
    for (const zoom of [0.7, 0.85, 1, 1.3])
      for (const width of [120, 300, 640])
        for (const label of [40, 93, 180, 260])
          for (let left = -width * zoom; left < view; left += 3) { // the group's left edge on the screen, px by px
            const t: [number, number, number] = [left, 64, zoom];
            const box = labelBox(0, width, t, label);
            if (!box || !onScreen(0, width, t)) continue;
            if (label * zoom > view - 2 * LABEL_EDGE) continue; // a label wider than the screen cannot fit anywhere
            expect(box.from, `zoom ${zoom} width ${width} label ${label} left ${left}`).toBeGreaterThanOrEqual(LABEL_EDGE - 0.01);
            expect(box.to, `zoom ${zoom} width ${width} label ${label} left ${left}`).toBeLessThanOrEqual(view - LABEL_EDGE + 0.01);
          }
  });

  it('stays over its own group when part of the group is cut', () => {
    for (let left = -280; left < view; left += 3) {
      const t: [number, number, number] = [left, 64, 1], p = labelPlace(300, 0, t, view, 93);
      if (p.hide) continue;
      expect(p.at - 93 / 2).toBeGreaterThanOrEqual(-0.01);
      expect(p.at + 93 / 2).toBeLessThanOrEqual(300.01);
    }
  });

  it('hides when only a sliver of the group shows (its left edge near the right side of the screen)', () => {
    // a step framed by stepViewport at STEP_FLOOR: a group starting about 350 px across shows ~27 px, under a 93 px label
    const step = { x: 0, y: 0, width: 5 * 340 - 40, height: 400 };
    const vp = stepViewport(step, { width: view, height: 852 }, PHONE_PAD);
    const x = (350 - vp.x) / vp.zoom;
    expect(labelPlace(300, x, [vp.x, vp.y, vp.zoom], view, 93).hide).toBe(true);
  });

  it('centres on the visible part of a group cut at the right edge', () => {
    const p = labelPlace(600, 0, [16, 64, 1], view, 93);
    expect(p).toEqual({ at: (view - 2 * LABEL_EDGE) / 2, hide: false });
  });

  it('keeps a group that fits the screen centred over the whole of it', () => {
    expect(labelPlace(300, 0, [40, 64, 1], view, 93)).toEqual({ at: 150, hide: false });
  });

  it('moves the label of a narrow group at the screen side in from that side', () => {
    const box = labelBox(0, 60, [20, 64, 1], 120)!; // a 60 px group 20 px from the left, its label twice as wide
    expect(box.from).toBeGreaterThanOrEqual(LABEL_EDGE);
  });

  it('keeps clear of the safe-area insets as the board does', () => {
    const wide = { left: LABEL_EDGE + 47, right: LABEL_EDGE + 47 };
    const box = labelBox(0, 1000, [-100, 64, 1], 93, wide)!;
    expect(box.from).toBeGreaterThanOrEqual(wide.left - 0.01);
    expect(box.to).toBeLessThanOrEqual(view - wide.right + 0.01);
  });

  // A guard on the wiring, not a layout test: the label, the folding header and the counts line all take the place.
  it('Zone places the label, the folding header and the counts line', () => {
    const zone = fs.readFileSync(path.resolve(__dirname, '../src/entities/group/ui/Zone.tsx'), 'utf8');
    expect(zone.match(/className="z[lc][^"]*"[^>]*style=\{place\}/g)?.length).toBe(3);
  });
});
