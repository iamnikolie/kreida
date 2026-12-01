import { describe, expect, it } from 'vitest';
import type { Board } from '@entities/board';
import { measureCards, SLACK } from './useFitCheck';

// Just enough of the DOM for measureCards: boxes with scroll and client sizes, no layout engine.
interface Box { sw?: number; cw?: number; sh?: number; ch?: number; skip?: boolean }
const el = (b: Box) => ({
  scrollWidth: b.sw ?? 100, clientWidth: b.cw ?? 100, scrollHeight: b.sh ?? 20, clientHeight: b.ch ?? 20,
  closest: () => (b.skip ? {} : null),
});
const img = (ok: boolean) => ({ complete: true, naturalWidth: ok ? 10 : 0 });
const card = (id: string, root: Box, inner: Box[] = [], picture?: ReturnType<typeof img>) => ({
  dataset: { id },
  querySelector: (sel: string) => (sel === '.card' ? { ...el(root), querySelectorAll: () => inner.map(el), querySelector: () => picture ?? null } : null),
});
const page = (...cards: ReturnType<typeof card>[]) => ({ querySelectorAll: () => cards }) as unknown as ParentNode;
const board = (nodes: Partial<Board['nodes'][number]>[]) => ({ nodes, steps: [] }) as unknown as Board;
const all = () => true;

describe('measuring cards', () => {
  it('finds text that outgrows its box by more than the slack, the widest overflow of a card', () => {
    const found = measureCards(page(
      card('fits', {}, [{ sw: 100 + SLACK }]),
      card('wide', {}, [{ sw: 140 }, { sh: 30 }]),
      card('tall', { sh: 90, ch: 60 }),
    ), board([{ id: 'fits' }, { id: 'wide' }, { id: 'tall' }]), all);
    expect([...found]).toEqual([['wide', { clip: 40 }], ['tall', { clip: 30 }]]);
  });

  it('leaves out what sits over the edge on purpose, a card only outgrown sideways, and empty boxes', () => {
    const found = measureCards(page(
      card('a', { sw: 140 }, [{ sw: 500, skip: true }, { sw: 300, cw: 0, sh: 0, ch: 0 }]),
    ), board([{ id: 'a' }]), all);
    expect(found.size).toBe(0);
  });

  it('names a picture the board could not read and one the browser could not draw', () => {
    const found = measureCards(page(
      card('gone', {}), card('broken', {}, [], img(false)), card('shown', {}, [], img(true)),
    ), board([
      { id: 'gone', image: { error: 'missing' } }, { id: 'broken', image: { sha256: 'a' } }, { id: 'shown', image: { sha256: 'b' } },
    ]), all);
    expect([...found]).toEqual([['gone', { image: 'missing' }], ['broken', { image: 'not-loaded' }]]);
  });

  it('measures only the cards the view shows', () => {
    const found = measureCards(page(card('a', {}, [{ sw: 200 }]), card('b', {}, [{ sw: 200 }])), board([{ id: 'a' }, { id: 'b' }]), id => id === 'b');
    expect([...found.keys()]).toEqual(['b']);
  });
});
