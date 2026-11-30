// Card geometry. Layout runs before the DOM exists, so sizes are estimated from the text, generously.
import { Position } from '@xyflow/react';
import type { BNode, Dir } from '@shared/api';
import { hasIcon } from '@shared/lib';
import { gridGeom } from './grid';
import { noteHeight, noteWidth } from './note';

// Table cards (nodes with fields): fixed geometry, so FK edges can attach to a row exactly.
// Row height must match `.card.table .tr` in card.css.
export const ROW = 24;
export const BORDER = 1.5;

const tableWidth = (n: BNode) => n.width ?? Math.min(360, Math.max(220,
  n.title.length * 8.9 + 40 + (hasIcon(n) ? 28 : 0),
  ...n.fields!.map(f => (f.name.length + (f.ref ? f.ref.length + 3 : 0) + (f.note ? f.note.length + 2 : 0)) * 7.4 + 32)));

export function headH(n: BNode) {
  const dl = n.text ? Math.ceil((n.text.length * 7.3) / (tableWidth(n) - 28 - (hasIcon(n) ? 28 : 0))) : 0;
  return 20 + 21 + (dl ? 4 + dl * 18 : 0);
}

/** Table rows sit on the in/out sides of the flow; TB/BT boards still put them left/right. */
export const rowSides = (dir: Dir): [Position, Position] =>
  (dir === 'RL' ? [Position.Right, Position.Left] : [Position.Left, Position.Right]);

/** On a phone a card is at most this wide, and its title wraps to at most two lines (D-2026-10-29-02, row a). */
export const PHONE_CARD_MAX = 168;
/** A table or a note on a phone: wider than a card, so its columns and prose still read. */
export const PHONE_TABLE_MAX = 320;
/** The lane caption above a card's title on a phone: its 14 px line and the 3 px gap (`.card .cap`). */
const CAPTION = 17;

/** A card's picture never stands taller than this: a tall one fits inside, whole. */
export const IMAGE_MAX = 360;
/** What stands in for a picture that cannot be shown. */
export const IMAGE_BROKEN = 40;
/** The gap between a picture and the text under it. */
const IMAGE_GAP = 8;
/** A card with a picture is wider than a card of text, or the picture says little. */
const IMAGE_CARD = 300;
/** The card's padding and borders around its picture (`.card` in card.css). */
const IMAGE_INSET = 39;

/** The height of a card's picture at the card's width, without the gap. */
export function imageHeight(n: Pick<BNode, 'image'>, cardWidth: number): number {
  if (!n.image) return 0;
  if (n.image.error || !n.image.w || !n.image.h) return IMAGE_BROKEN;
  return Math.min(IMAGE_MAX, Math.ceil(((cardWidth - IMAGE_INSET) * n.image.h) / n.image.w));
}
const imageRoom = (n: BNode, cardWidth: number) => (n.image ? imageHeight(n, cardWidth) + IMAGE_GAP : 0);

export interface SizeOpts {
  /** A phone held upright: cards are narrower. */
  phone?: boolean;
  /** The card carries its lane's name above the title. */
  caption?: boolean;
}

/**
 * The height a card's live chip takes: its 7 px gap and 19 px line (a little more than the chip itself), 30 px in all. On a
 * phone the chip may not fit its card's 168 px on one line: its dot, label and value then flow onto more lines (the CSS lets
 * them), so a live value is never cut short. The label's width is known here, the value's is not: a short one is assumed.
 */
function chipHeight(n: BNode, inner: number, phone: boolean): number {
  if (!n.live) return 0;
  if (!phone) return 30;
  const room = inner - 18, label = n.live.label ? n.live.label.length * 6.6 + 6 : 0; // 18: the chip's own padding
  return 11 + 19 * Math.ceil((13 + label + 34) / room); // the dot and its gap, the label and its gap, a short value
}

/** A pill grows with its text up to this width; text that needs more makes the card a box (see `pillFits`). */
const PILL_MAX = 320;

/** The width of a card drawn as a pill (`kind: who`, `shape: pill`). */
function pillWidth(n: BNode, phone: boolean): number {
  const w = Math.max(110, n.title.length * 9.5 + 60, n.text.length * 7.6 + 60) + (hasIcon(n) ? 26 : 0);
  return Math.min(n.width ?? Math.min(w, PILL_MAX), phone ? PHONE_CARD_MAX : Infinity);
}

/**
 * Whether a `who` or `shape: pill` card is drawn as a pill: its text fits on one line, and it has no tags or picture.
 * Otherwise it is a box of the same colours, as tall as its text, so nothing is cut at the rounded ends.
 */
export function pillFits(n: BNode, phone = false): boolean {
  if (n.kind !== 'who' && n.shape !== 'pill') return false;
  if (n.who?.length || n.image) return false;
  return !n.text || n.text.length * 7.6 + 44 + (hasIcon(n) ? 26 : 0) <= pillWidth(n, phone);
}

/** Tags (`who:`) on a card: the gap above them, rows of 20 px tags 4 px apart (`.card .who` in card.css). */
export const TAG_H = 20, TAG_GAP = 4, TAGS_TOP = 8;
/** A tag's estimated width: agents are set in a monospace face, people in the card's. */
export const tagWidth = (c: { kind: string; name: string }) => Math.ceil(c.name.length * (c.kind === 'agent' ? 7.3 : 7) + 18);

/** The height a card's tags take inside `inner` px, packed in rows. */
export function tagsHeight(n: Pick<BNode, 'who'>, inner: number): number {
  if (!n.who?.length) return 0;
  let rows = 1, x = 0;
  for (const c of n.who) {
    const w = Math.min(tagWidth(c), inner);
    if (x && x + TAG_GAP + w > inner) { rows++; x = w; } else x += (x ? TAG_GAP : 0) + w;
  }
  return TAGS_TOP + rows * TAG_H + (rows - 1) * TAG_GAP;
}

export function size(n: BNode, { phone = false, caption = false }: SizeOpts = {}) {
  if (n.fields) return { width: tableWidth(n), height: Math.ceil(2 * BORDER + headH(n) + n.fields.length * ROW + 6) };
  if (n.rows) {
    const g = gridGeom(n, phone ? { view: PHONE_TABLE_MAX } : {});
    return { width: g.width, height: g.height };
  }
  if (n.kind === 'note' && n.text) {
    const width = Math.min(noteWidth(n), phone ? PHONE_TABLE_MAX : Infinity);
    return { width, height: noteHeight(n, width) + (caption ? CAPTION : 0) + imageRoom(n, width) + tagsHeight(n, width - 36) };
  }
  const most = phone ? PHONE_CARD_MAX : Infinity, lines = (n: number) => (phone ? Math.min(n, 2) : n), extra = caption ? CAPTION : 0;
  if (pillFits(n, phone)) {
    const width = pillWidth(n, phone);
    const tl = lines(Math.max(1, Math.ceil((n.title.length * 9.5) / (width - 40 - (hasIcon(n) ? 26 : 0)))));
    const chip = phone ? chipHeight(n, width - 40 - (hasIcon(n) ? 26 : 0), true) : 0; // a pill's chip counts on a phone, where a value must not drop
    return { width, height: (n.text ? 66 : 48) + (tl - 1) * 21 + chip + extra };
  }
  const width = Math.min(n.width ?? (n.image ? IMAGE_CARD : n.kind === 'note' ? 210 : 236), most);
  const inner = width - 36 - (hasIcon(n) ? 28 : 0);
  const tl = lines(Math.max(1, Math.ceil((n.title.length * 8.9) / inner)));
  // on a phone the icon takes its column from the text too, and a column this narrow wastes a share of each line to word breaks
  const dl = n.text ? Math.ceil((n.text.length * 7.3) / ((width - 36 - (phone && hasIcon(n) ? 28 : 0)) * (phone ? 0.85 : 1))) : 0;
  return { width, height: Math.max(58, 30 + tl * 21 + (dl ? 6 + dl * 18 : 0) + tagsHeight(n, inner) + chipHeight(n, inner, phone) + extra) + imageRoom(n, width) };
}
