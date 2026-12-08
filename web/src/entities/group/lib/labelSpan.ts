/** Room a label keeps from the side of a phone's screen, as the board keeps (PHONE_PAD's sides). */
export const LABEL_EDGE = 16;

/**
 * The part of a group a phone shows, in the group's own px: its label is centred there, not over the whole group. A
 * step wider than the screen sits at the left and runs off the right side (stepViewport), so a label centred over the
 * whole group lands at the cut or past it. `x`: the group's left in flow units; `transform`: the view's [x, y, zoom].
 * null: the whole group shows, or none of it does - the label keeps its place.
 */
export function labelSpan(width: number, x: number, [tx, , zoom]: readonly [number, number, number], view: number, edge = LABEL_EDGE): { left: number; right: number } | null {
  if (width <= 0 || zoom <= 0 || view <= 0) return null;
  const lo = Math.max(0, (edge - tx) / zoom - x), hi = Math.min(width, (view - edge - tx) / zoom - x);
  if (hi <= lo || (lo <= 0 && hi >= width)) return null;
  return { left: Math.round(lo), right: Math.round(width - hi) };
}
