// On a phone a step wider than the screen sits at the left and runs off the right side (stepViewport), so a group's
// label centred over the whole group was cut at the right edge or left the screen (T-1128). The label is centred over
// the part of the group the screen shows instead.
import { describe, expect, it } from 'vitest';
import { labelSpan, LABEL_EDGE } from '@entities/group';
import { stepViewport, PHONE_PAD } from '@features/fit-view/lib/phone';

const view = { width: 393, height: 852 }; // iPhone 15

/** The label's box on the screen: the span labelSpan gives (or the whole group), in screen px. */
function onScreen(x: number, width: number, t: [number, number, number]) {
  const s = labelSpan(width, x, t, view.width) ?? { left: 0, right: 0 };
  return { from: (x + s.left) * t[2] + t[0], to: (x + width - s.right) * t[2] + t[0] };
}

describe('a group label on a phone', () => {
  // five groups side by side, 300 wide with 40 between: a step far wider than the screen even at STEP_FLOOR
  const groups = Array.from({ length: 5 }, (_, i) => ({ x: i * 340, width: 300 }));
  const step = { x: 0, y: 0, width: 5 * 340 - 40, height: 400 };
  const vp = stepViewport(step, view, PHONE_PAD);
  const t: [number, number, number] = [vp.x, vp.y, vp.zoom];

  it('stays inside the screen for every group the screen shows', () => {
    for (const g of groups) {
      const left = g.x * t[2] + t[0], right = (g.x + g.width) * t[2] + t[0];
      if (right <= 0 || left >= view.width) continue; // off the screen: nothing to read
      const box = onScreen(g.x, g.width, t);
      expect(box.from).toBeGreaterThanOrEqual(LABEL_EDGE - 0.5);
      expect(box.to).toBeLessThanOrEqual(view.width - LABEL_EDGE + 0.5);
      expect(box.to).toBeGreaterThan(box.from);
    }
  });

  it('a group cut at the right edge centres its label on its visible part', () => {
    const cut = groups.find(g => g.x * t[2] + t[0] < view.width && (g.x + g.width) * t[2] + t[0] > view.width)!;
    expect(cut).toBeDefined();
    const s = labelSpan(cut.width, cut.x, t, view.width)!;
    expect(s.left).toBe(0);
    expect(s.right).toBeGreaterThan(0);
  });

  it('a group that fits the screen keeps its label centred over the whole of it', () => {
    expect(labelSpan(300, 0, [40, 64, 1], view.width)).toBeNull();
  });

  it('a group off the screen keeps its label where it was', () => {
    expect(labelSpan(300, 1000, [16, 64, 1], view.width)).toBeNull();
    expect(labelSpan(300, -1000, [16, 64, 1], view.width)).toBeNull();
  });

  it('a group cut at the left edge (panned past) centres its label on what is left of it', () => {
    const s = labelSpan(300, 0, [-200, 64, 1], view.width)!;
    expect(s.left).toBe(216);
    expect(s.right).toBe(0);
  });

  it('the label and the counts line under it take the span, the folding header too', async () => {
    const fs = await import('node:fs'), path = await import('node:path');
    const zone = fs.readFileSync(path.resolve(__dirname, '../src/entities/group/ui/Zone.tsx'), 'utf8');
    expect(zone.match(/className="z[lc][^"]*"[^>]*style=\{place\}/g)?.length).toBe(3);
  });
});
