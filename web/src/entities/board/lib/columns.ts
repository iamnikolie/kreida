import type { Edge, Node } from '@xyflow/react';
import type { BEdge, BNode, Board, Pos } from '@shared/api';
import { size } from '@entities/card/@x/board';
import { COUNTS_LINE, countsOf } from './counts';
import { edgesOf } from './edges';
import { straight } from './straight';

// layout: columns — top-level groups are columns of equal width and height, side by side and aligned at the top: the
// stages of a flow, read left to right. Cards stack inside their column in file order, as wide as the column; a group
// inside a column is a box in that stack, at the place of its first card. An arrow joins each column's header to the
// next one, so the flow needs no edges; edges the board draws run straight. Cards in no group make a last column without
// a header. On a phone the columns stack top to bottom and the arrows point down.

const PAD = 18, HEAD = 52, GY = 14, PB = 18, GX = 64, PHONE_GY = 40;
const SUB_PAD = 12, SUB_HEAD = 40, CARD = 236;
const NONE = '__none';

type Box = { x: number; y: number; w: number; h: number };
type Item = { card: BNode } | { sub: string; cards: BNode[] };

/** A card's size when it fills `inner` px: tables keep their own width, everything else is as wide as the room. */
function fill(n: BNode, inner: number, phone: boolean) {
  if (n.fields || n.rows || n.width != null) return size(n, { phone });
  return size({ ...n, width: inner }, { phone });
}

export function columns(b: Board, pos: Pos, board: string, phone: boolean): { nodes: Node[]; edges: Edge[] } {
  const groups = new Map(b.groups.map(g => [g.id, g]));
  const parentOf = (g: string | null) => { const p = g ? groups.get(g)?.parent ?? null : null; return p && groups.has(p) ? p : null; };
  const topOf = (g: string | null): string => { let i = 0; while (g && parentOf(g) && i++ < groups.size) g = parentOf(g); return g && groups.has(g) ? g : NONE; };
  const childOf = (top: string, g: string): string => { let i = 0; while (parentOf(g) !== top && i++ < groups.size) g = parentOf(g)!; return g; };

  const cols = [...b.groups.filter(g => !parentOf(g.id)).map(g => g.id), ...(b.nodes.some(n => topOf(n.group) === NONE) ? [NONE] : [])];
  const items = new Map<string, Item[]>(cols.map(c => [c, []]));
  for (const n of b.nodes) {
    const top = topOf(n.group), list = items.get(top)!;
    if (top === NONE || n.group === top) { list.push({ card: n }); continue; }
    const sub = childOf(top, n.group!);
    let box = list.find(i => 'sub' in i && i.sub === sub) as { sub: string; cards: BNode[] } | undefined;
    if (!box) list.push(box = { sub, cards: [] });
    box.cards.push(n);
  }

  // one width for every column: the widest card's, at least a card's
  const natural = (n: BNode, sub: boolean) => size(n, { phone }).width + (sub ? 2 * SUB_PAD : 0);
  const inner = Math.max(phone ? 0 : CARD, ...[...items.values()].flat().flatMap(i => ('card' in i ? [natural(i.card, false)] : i.cards.map(n => natural(n, true)))));
  const colW = inner + 2 * PAD;

  // each column's stack, relative to the column's top left
  type Placed = { n: BNode; x: number; y: number; w: number; h: number; parent: string };
  const placed: Placed[] = [], subs: { id: string; x: number; y: number; w: number; h: number; col: string }[] = [];
  const counts = new Map(cols.map(c => [c, c === NONE ? undefined : countsOf(b, c)]));
  const headOf = (c: string) => (c === NONE ? PAD : HEAD + (counts.get(c) ? COUNTS_LINE : 0));
  const heights = new Map<string, number>();
  for (const c of cols) {
    let y = headOf(c);
    items.get(c)!.forEach((it, i) => {
      if (i) y += GY;
      if ('card' in it) {
        const sz = fill(it.card, inner, phone);
        placed.push({ n: it.card, x: PAD + (inner - sz.width) / 2, y, w: sz.width, h: sz.height, parent: c });
        y += sz.height;
        return;
      }
      const subInner = inner - 2 * SUB_PAD, subHead = SUB_HEAD + (countsOf(b, it.sub) ? COUNTS_LINE : 0);
      let sy = subHead;
      it.cards.forEach((n, j) => {
        const sz = fill(n, subInner, phone);
        if (j) sy += GY;
        placed.push({ n, x: SUB_PAD + (subInner - sz.width) / 2, y: sy, w: sz.width, h: sz.height, parent: it.sub });
        sy += sz.height;
      });
      subs.push({ id: it.sub, x: PAD, y, w: inner, h: sy + SUB_PAD, col: c });
      y += sy + SUB_PAD;
    });
    heights.set(c, y + PB);
  }
  const colH = Math.max(...heights.values(), HEAD + 58 + PB);

  // columns side by side, all as tall as the tallest; on a phone stacked, each as tall as its cards
  const colBox = new Map<string, Box>();
  let at = 0;
  for (const c of cols) {
    const h = phone ? heights.get(c)! : colH;
    colBox.set(c, phone ? { x: 0, y: at, w: colW, h } : { x: at, y: 0, w: colW, h });
    at += (phone ? h + PHONE_GY : colW + GX);
  }

  const out: Node[] = [];
  const abs = new Map<string, Box>();
  for (const c of cols) {
    const g = groups.get(c), box = colBox.get(c)!;
    out.push({ id: c, type: 'zone', position: { x: box.x, y: box.y }, zIndex: -1, draggable: false,
      data: { label: g?.label ?? '', kind: g?.kind ?? null, dir: 'TB', pdir: phone ? 'TB' : 'LR', column: true, counts: counts.get(c) },
      style: { width: box.w, height: box.h } });
    abs.set(c, box);
  }
  for (const s of subs) {
    const g = groups.get(s.id)!, col = colBox.get(s.col)!;
    out.push({ id: s.id, type: 'zone', parentId: s.col, position: { x: s.x, y: s.y }, zIndex: -1, draggable: false,
      data: { label: g.label, kind: g.kind, dir: 'TB', pdir: 'TB', counts: countsOf(b, s.id) }, style: { width: s.w, height: s.h } });
    abs.set(s.id, { x: col.x + s.x, y: col.y + s.y, w: s.w, h: s.h });
  }
  for (const p of placed) {
    const position = pos[p.n.id] ?? { x: p.x, y: p.y };
    out.push({ id: p.n.id, type: 'card', parentId: p.parent, expandParent: true, position,
      data: { ...p.n, dir: phone ? 'TB' : 'LR', board, ...(phone ? { phone } : {}) }, style: { width: p.w, height: p.h } });
    const o = abs.get(p.parent)!;
    abs.set(p.n.id, { x: o.x + position.x, y: o.y + position.y, w: p.w, h: p.h });
  }

  // the flow: header to header (on a phone, column to column, downwards)
  const flow: BEdge[] = [], routes = new Map<string, ReturnType<typeof straight>>();
  const named = cols.filter(c => c !== NONE);
  named.slice(1).forEach((c, i) => {
    const a = colBox.get(named[i])!, z = colBox.get(c)!, id = `__flow:${named[i]}:${c}`;
    flow.push({ id, from: named[i], to: c, label: '' });
    routes.set(id, phone ? straight(a, z) : straight({ ...a, h: HEAD }, { ...z, h: HEAD }));
  });
  const drawn = b.edges.filter(e => !e.hidden && abs.has(e.from) && abs.has(e.to));
  for (const e of drawn) routes.set(e.id, straight(abs.get(e.from)!, abs.get(e.to)!));
  const edges = edgesOf([...flow, ...drawn], routes);
  for (const e of edges) if (e.id.startsWith('__flow:')) e.className = 'flow';
  return { nodes: out, edges };
}
