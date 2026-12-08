/** Room a label keeps from the side of a phone's screen, as the board keeps (PHONE_PAD's sides), before safe-area insets. */
export const LABEL_EDGE = 16;

export interface LabelPlace {
  /** The label's centre, in the group's own px from its left edge. */
  at: number;
  /** Too little of the group shows to hold its label on one line: no label rather than one past the screen's edge. */
  hide: boolean;
}

/**
 * Where a group's label goes on a phone, on one line (`label`: its width in flow px, the counts line's when wider).
 * A step wider than the screen sits at the left and runs off the right side (stepViewport), so a label centred over the
 * whole group lands at the cut or past it. The label is centred over the part of the group on the screen, inside
 * `side` px from each screen edge; when that part is narrower than the label it hides. A group wholly on the screen and
 * narrower than its label keeps it centred over itself, moved in from the screen's sides. `x`: the group's left in
 * flow units; `transform`: the view's [x, y, zoom]; `view`: the screen's width.
 */
export function labelPlace(width: number, x: number, [tx, , zoom]: readonly [number, number, number], view: number, label: number,
  side: { left: number; right: number } = { left: LABEL_EDGE, right: LABEL_EDGE }): LabelPlace {
  const centre = { at: width / 2, hide: false };
  if (width <= 0 || zoom <= 0 || view <= 0) return centre;
  const sLo = (side.left - tx) / zoom - x, sHi = (view - side.right - tx) / zoom - x; // the screen inside its sides, in group px
  const lo = Math.max(0, sLo), hi = Math.min(width, sHi);
  if ((x + width) * zoom + tx <= 0 || x * zoom + tx >= view) return centre; // off the screen: nothing to read
  if (lo <= 0 && hi >= width) {
    if (label <= width || label >= sHi - sLo) return centre;
    return { at: Math.min(Math.max(width / 2, sLo + label / 2), sHi - label / 2), hide: false };
  }
  if (hi - lo < label) return { at: Math.max(lo, 0), hide: true };
  return { at: (lo + hi) / 2, hide: false };
}
