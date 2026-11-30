// layout: columns, bands, stage headers, tags on cards and the pill that becomes a box (T-506).
import { describe, expect, it } from 'vitest';
import fs from 'node:fs';
import path from 'node:path';
import type { Node } from '@xyflow/react';
import { layout, type Board } from '@entities/board';
import { size } from '@entities/card/@x/board';
import { pillFits, tagsHeight } from '../src/entities/card/lib/geometry';

globalThis.innerWidth = 1600; globalThis.innerHeight = 900;
const board = (f: string) => JSON.parse(fs.readFileSync(path.join(__dirname, 'fixtures', f), 'utf8')) as Board;

/** Every node's box in canvas coordinates. */
function boxes(nodes: Node[]) {
  const byId = new Map(nodes.map(n => [n.id, n]));
  return Object.fromEntries(nodes.map(n => {
    let x = n.position.x, y = n.position.y;
    for (let p = byId.get(n.parentId ?? ''); p; p = byId.get(p.parentId ?? '')) { x += p.position.x; y += p.position.y; }
    return [n.id, { x, y, w: Number(n.style!.width), h: Number(n.style!.height) }];
  }));
}

describe('layout: columns', () => {
  it('top-level groups are columns of one width and one height, aligned at the top, in file order', async () => {
    const { nodes } = await layout(board('columns.json'), {}, 'x');
    const b = boxes(nodes), cols = ['find', 'sell', 'deliver', '__none'].map(id => b[id]);
    expect(new Set(cols.map(c => c.y)).size).toBe(1);
    expect(new Set(cols.map(c => c.w)).size).toBe(1);
    expect(new Set(cols.map(c => c.h)).size).toBe(1);
    for (let i = 1; i < cols.length; i++) expect(cols[i].x).toBeGreaterThan(cols[i - 1].x + cols[i - 1].w);
  });

  it('cards stack down their column in file order, as wide as it; an inner group is a box in the stack', async () => {
    const { nodes } = await layout(board('columns.json'), {}, 'x');
    const b = boxes(nodes);
    expect(b.f1.y).toBeLessThan(b.f2.y);
    expect(b.f2.y).toBeLessThan(b.f3.y);
    expect(b.f1.w).toBe(b.f3.w);
    expect(b.f1.x).toBe(b.f2.x);
    expect(nodes.find(n => n.id === 'qa')!.parentId).toBe('deliver');
    expect(nodes.find(n => n.id === 'd2')!.parentId).toBe('qa');
    expect(b.d1.y).toBeLessThan(b.qa.y);
    expect(b.qa.y + b.qa.h).toBeLessThan(b.d4.y);
    expect(nodes.find(n => n.id === 'loose')!.parentId).toBe('__none');
  });

  it('an arrow runs from each stage header to the next, and the board\'s own edges are drawn', async () => {
    const { edges } = await layout(board('columns.json'), {}, 'x');
    expect(edges.filter(e => e.id.startsWith('__flow:')).map(e => [e.source, e.target])).toEqual([['find', 'sell'], ['sell', 'deliver']]);
    expect(edges.map(e => [e.source, e.target])).toEqual(expect.arrayContaining([['p2', 's1'], ['f2', 's1']]));
    for (const e of edges) expect((e.data as { points?: unknown[] }).points?.length).toBe(2);
  });

  it('counts name distinct agents and people, and gap cards, for groups that ask', async () => {
    const { nodes } = await layout(board('columns.json'), {}, 'x');
    const counts = (id: string) => (nodes.find(n => n.id === id)!.data as { counts?: unknown }).counts;
    expect(counts('find')).toEqual({ agents: 2, people: 1, gaps: 1 });
    expect(counts('deliver')).toEqual({ agents: 2, people: 1, gaps: 1 });
    expect(counts('qa')).toBeUndefined();
  });

  it('on a phone the columns stack down the screen', async () => {
    const { nodes, edges } = await layout(board('columns.json'), {}, 'x', { phone: true });
    const b = boxes(nodes);
    expect(b.find.x).toBe(b.sell.x);
    expect(b.sell.y).toBeGreaterThan(b.find.y + b.find.h);
    expect(edges.some(e => e.id === '__flow:find:sell')).toBe(true);
  });
});

describe('bands', () => {
  it('a top band spans the board above it, a bottom band below it, and both hold their cards in a row', async () => {
    const { nodes } = await layout(board('columns.json'), {}, 'x');
    const b = boxes(nodes), main = ['find', 'sell', 'deliver', '__none'].map(id => b[id]);
    const left = Math.min(...main.map(c => c.x)), right = Math.max(...main.map(c => c.x + c.w));
    const top = Math.min(...main.map(c => c.y)), bottom = Math.max(...main.map(c => c.y + c.h));
    expect(b.people.y + b.people.h).toBeLessThan(top);
    expect(b.infra.y).toBeGreaterThan(bottom);
    for (const band of [b.people, b.infra]) { expect(band.x).toBe(left); expect(band.w).toBe(right - left); }
    expect(b.p1.y).toBe(b.p2.y);
    expect(b.p1.x).toBeLessThan(b.p2.x);
    expect(nodes.find(n => n.id === 'p1')!.parentId).toBe('people');
  });

  it('works under the ELK layout too, and a board without bands lays out as before', async () => {
    const auto = { ...board('columns.json'), layout: 'auto' } as Board;
    const { nodes } = await layout(auto, {}, 'x');
    const b = boxes(nodes);
    expect(b.people.y + b.people.h).toBeLessThan(Math.min(b.find.y, b.sell.y, b.deliver.y));
    const plain = board('steps.json');
    expect(plain.groups.some(g => g.band)).toBe(false);
  });

  it('a saved position moves a band card inside its band', async () => {
    const { nodes } = await layout(board('columns.json'), { p1: { x: 7, y: 9 } }, 'x');
    expect(nodes.find(n => n.id === 'p1')!.position).toEqual({ x: 7, y: 9 });
  });
});

describe('lanes with stages', () => {
  it('heads each column with its stage, above the lanes, and stacks cards of one lane and step', async () => {
    const { nodes } = await layout(board('lanes-stages.json'), {}, 'x');
    const b = boxes(nodes);
    expect(nodes.filter(n => n.type === 'stage').map(n => (n.data as { label: string }).label)).toEqual(['Find', 'Sell', 'Sign']);
    expect(b.__stage0.y + b.__stage0.h).toBeLessThan(b.owner.y);
    expect(b.a.x).toBe(b.b.x);
    expect(b.a.y).toBeLessThan(b.b.y);
    expect(b.__stage1.x).toBeLessThanOrEqual(b.d.x);
    expect(b.__stage2.w).toBeGreaterThan(0); // a stage without cards keeps its column
  });
});

describe('cards', () => {
  const card = (over: Partial<Board['nodes'][number]>) =>
    ({ id: 'c', title: 'Card', text: '', kind: 'plain', group: null, icon: null, shape: null, width: null, step: null, fields: null, live: null, ...over }) as Board['nodes'][number];

  it('tags add their rows to a card\'s height and wrap when they do not fit', () => {
    expect(tagsHeight(card({}), 200)).toBe(0);
    const one = tagsHeight(card({ who: [{ kind: 'agent', name: 'crm' }] }), 200);
    const many = tagsHeight(card({ who: Array.from({ length: 8 }, (_, i) => ({ kind: 'person' as const, name: `Person ${i}` })) }), 200);
    expect(one).toBe(28);
    expect(many).toBeGreaterThan(one * 2);
    expect(size(card({ who: [{ kind: 'agent', name: 'crm' }] })).height).toBeGreaterThan(size(card({})).height);
  });

  it('a who card is a pill while its text fits a line, else a box tall enough for all of it', () => {
    expect(pillFits(card({ kind: 'who', title: 'Boris', text: 'sales' }))).toBe(true);
    const long = card({ kind: 'who', title: 'Anna', text: 'owner and the person who signs every contract and invoice we send' });
    expect(pillFits(long)).toBe(false);
    expect(size(long).height).toBeGreaterThan(size(card({ kind: 'who', title: 'Anna', text: 'owner' })).height);
    expect(pillFits(card({ kind: 'who', title: 'Boris', who: [{ kind: 'agent', name: 'crm' }] }))).toBe(false);
    expect(pillFits(card({ kind: 'plain' }))).toBe(false);
  });
});
