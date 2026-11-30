import type { Edge, Node } from '@xyflow/react';
import type { BNode, Board, Pos } from '@shared/api';
import { size } from '@entities/card/@x/board';
import type { RoutedData } from '@entities/edge/@x/board';
import { boundsOf } from './bounds';
import { COUNTS_LINE, countsOf } from './counts';
import { edgesOf } from './edges';
import { straight } from './straight';

// Bands (`band: top|bottom` on a top-level group): rows as wide as the board, above or below whatever the layout drew —
// the people over a flow, the shared infrastructure under it. A band's cards (those of its inner groups too) sit in a
// row in file order, centred, and wrap when the row is wider than the board. Bands stack in file order, outwards: the
// first top band is the one nearest the board. Edges to and from a band's cards run straight.

const PAD = 24, HEAD = 48, GX = 16, GY = 14, PB = 22, GAP = 40, MIN = 300;

type Box = { x: number; y: number; w: number; h: number };
type Laid = { nodes: Node[]; edges: Edge[] };

/** The groups that are bands, and every group and card inside them. */
export function bandsOf(b: Board) {
  const groups = new Map(b.groups.map(g => [g.id, g]));
  const bandOf = (g: string | null): string | null => {
    for (let i = 0; g && i <= groups.size; i++) { const x = groups.get(g); if (!x) return null; if (x.band && !x.parent) return x.id; g = x.parent; }
    return null;
  };
  const bands = b.groups.filter(g => g.band && !g.parent);
  return { bands, bandOf };
}

/** Lays out `src` without its bands (`run`), then puts the bands above and below what it drew. */
export async function withBands(src: Board, pos: Pos, board: string, phone: boolean, run: (b: Board) => Promise<Laid>): Promise<Laid> {
  const { bands, bandOf } = bandsOf(src);
  if (!bands.length) return run(src);
  const inBand = (id: string) => !!bandOf(src.groups.some(g => g.id === id) ? id : src.nodes.find(n => n.id === id)?.group ?? null);
  const main: Board = {
    ...src,
    groups: src.groups.filter(g => !bandOf(g.id)),
    nodes: src.nodes.filter(n => !bandOf(n.group)),
    edges: src.edges.filter(e => !inBand(e.from) && !inBand(e.to)),
  };
  const laid = await run(main);
  const box = boundsOf(laid.nodes) ?? { x: 0, y: 0, width: 0, height: 0 };

  const sizes = new Map(src.nodes.filter(n => bandOf(n.group)).map(n => [n.id, size(n, { phone })]));
  const cardsOf = (id: string) => src.nodes.filter(n => bandOf(n.group) === id);
  const widest = Math.max(0, ...[...sizes.values()].map(s => s.width));
  const W = Math.max(box.width, widest + 2 * PAD, phone ? 0 : MIN);

  /** A band's cards in rows of at most `W - 2 * PAD`, each row centred; positions relative to the band. */
  const shape = (id: string) => {
    const head = HEAD + (countsOf(src, id) ? COUNTS_LINE : 0), room = W - 2 * PAD, rows: BNode[][] = [[]];
    let x = 0;
    for (const n of cardsOf(id)) {
      const w = sizes.get(n.id)!.width, row = rows[rows.length - 1];
      if (row.length && x + GX + w > room) { rows.push([n]); x = w; } else { row.push(n); x += (row.length > 1 ? GX : 0) + w; }
    }
    const at: { n: BNode; x: number; y: number }[] = [];
    let y = head;
    for (const row of rows.filter(r => r.length)) {
      const rowW = row.reduce((s, n, i) => s + sizes.get(n.id)!.width + (i ? GX : 0), 0), rowH = Math.max(...row.map(n => sizes.get(n.id)!.height));
      let cx = PAD + (room - rowW) / 2;
      for (const n of row) { const sz = sizes.get(n.id)!; at.push({ n, x: cx, y: y + (rowH - sz.height) / 2 }); cx += sz.width + GX; }
      y += rowH + GY;
    }
    return { at, h: Math.max(y - GY, head + 40) + PB };
  };

  const out = [...laid.nodes];
  const abs = absOf(laid.nodes);
  const x0 = box.x + (box.width - W) / 2;
  let top = box.y - GAP, bottom = box.y + box.height + GAP;
  for (const g of bands) {
    const { at, h } = shape(g.id);
    const y = g.band === 'top' ? (top -= h) : bottom;
    if (g.band === 'top') top -= GAP; else bottom += h + GAP;
    out.push({ id: g.id, type: 'zone', position: { x: x0, y }, zIndex: -1, draggable: false,
      data: { label: g.label, kind: g.kind, dir: 'LR', pdir: 'TB', band: true, counts: countsOf(src, g.id) }, style: { width: W, height: h } });
    abs.set(g.id, { x: x0, y, w: W, h });
    for (const p of at) {
      const sz = sizes.get(p.n.id)!, position = pos[p.n.id] ?? { x: p.x, y: p.y };
      out.push({ id: p.n.id, type: 'card', parentId: g.id, expandParent: true, position,
        data: { ...p.n, dir: 'TB', board, ...(phone ? { phone } : {}) }, style: { width: sz.width, height: sz.height } });
      abs.set(p.n.id, { x: x0 + position.x, y: y + position.y, w: sz.width, h: sz.height });
    }
  }

  const banded = src.edges.filter(e => !e.hidden && (inBand(e.from) || inBand(e.to)) && abs.has(e.from) && abs.has(e.to));
  const routes = new Map<string, RoutedData>(banded.map(e => [e.id, straight(abs.get(e.from)!, abs.get(e.to)!)]));
  return { nodes: out, edges: [...laid.edges, ...edgesOf(banded, routes)] };
}

/** Every laid-out node's box in canvas coordinates (a child sits relative to its parent). */
function absOf(nodes: Node[]): Map<string, Box> {
  const byId = new Map(nodes.map(n => [n.id, n])), out = new Map<string, Box>();
  for (const n of nodes) {
    let x = n.position.x, y = n.position.y;
    for (let p = byId.get(n.parentId ?? ''); p; p = byId.get(p.parentId ?? '')) { x += p.position.x; y += p.position.y; }
    out.set(n.id, { x, y, w: Number(n.style?.width ?? 0), h: Number(n.style?.height ?? 0) });
  }
  return out;
}
