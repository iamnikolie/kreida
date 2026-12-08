/** Room a label keeps from the side of a phone's screen, as the board keeps (PHONE_PAD's sides), before safe-area insets. */
export const LABEL_EDGE = 16;

/**
 * How a phone shows a group's label, in the group's own px:
 * - `line`: on one line at its own width, centred at `at` (from the group's left edge);
 * - `wrap`: wrapped inside `left`..`right` (px kept clear from each side of the group), as a label too long for the
 *   screen wraps over the whole group off a phone;
 * - `hide`: the part of the group on the screen is narrower than the label's longest word, so no label rather than one
 *   past the screen's edge;
 * - null: as off a phone, centred over the whole group.
 */
export type LabelPlace = { mode: 'line'; at: number } | { mode: 'wrap'; left: number; right: number } | { mode: 'hide' } | null;

/** A label's widths in flow px: on one line, and of its longest word (what it cannot wrap below). */
export interface LabelSize { line: number; word: number }

/**
 * Where a group's label goes on a phone (`label`: its widths, the counts line's where wider).
 * A step wider than the screen sits at the left and runs off the right side (stepViewport), so a label centred over the
 * whole group lands at the cut or past it. The label is centred over the part of the group on the screen, inside
 * `side` px from each screen edge. A label wider than that part wraps inside it, and hides only when that part
 * is narrower than its longest word; one wider than the whole screen never goes on one line.
 * `x`: the group's left in flow units; `transform`: the view's [x, y, zoom]; `view`: the screen's width.
 */
export function labelPlace(width: number, x: number, [tx, , zoom]: readonly [number, number, number], view: number, { line: label, word }: LabelSize,
  side: { left: number; right: number } = { left: LABEL_EDGE, right: LABEL_EDGE }): LabelPlace {
  if (width <= 0 || zoom <= 0 || view <= 0) return null;
  if ((x + width) * zoom + tx <= 0 || x * zoom + tx >= view) return null; // off the screen: nothing to read
  const sLo = (side.left - tx) / zoom - x, sHi = (view - side.right - tx) / zoom - x; // the screen inside its sides, in group px
  const lo = Math.max(0, sLo), hi = Math.min(width, sHi), usable = sHi - sLo;
  const whole = lo <= 0 && hi >= width;
  if (label < usable) { // fits on one line somewhere on the screen
    if (whole) return label <= width ? null : { mode: 'line', at: Math.min(Math.max(width / 2, sLo + label / 2), sHi - label / 2) };
    if (hi - lo >= label) return { mode: 'line', at: (lo + hi) / 2 };
  }
  if (whole) return null; // the group wraps it inside itself, and the whole group is on the screen
  if (hi - lo >= word) return { mode: 'wrap', left: lo, right: width - hi };
  return { mode: 'hide' };
}
