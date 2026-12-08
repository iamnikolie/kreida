import fs from 'node:fs';
import path from 'node:path';
import { describe, expect, it } from 'vitest';
import { layout, type Board } from '@entities/board';
import { checkBoard, fitScale, measureCards, MIN_SCALE, SLACK, smallStep, type CheckPage } from './useFitCheck';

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

describe('a step too small to read', () => {
  const slide = { width: 1920, height: 1200 };
  const deck = { nodes: [], steps: [{ title: 'All forty', show: [], hide: [] }, { title: '', show: [], hide: [] }] } as unknown as Board;
  const row = (cards: number) => ({ x: 0, y: 0, width: cards * 316, height: 110 }); // cards 238 px wide, 78 px apart

  it('fits a box as the desktop view does: room for the title, at most 1.3, at least 0.1', () => {
    expect(fitScale({ x: 0, y: 0, width: 300, height: 100 }, slide)).toBe(1.3);
    expect(fitScale({ x: 0, y: 0, width: 1824, height: 100 }, slide)).toBe(1);
    expect(fitScale({ x: 0, y: 0, width: 100, height: 2044 }, slide)).toBe(0.5);
    expect(fitScale({ x: 0, y: 0, width: 100000, height: 100 }, slide)).toBe(0.1);
  });

  it('names a step of forty cards in a row, with its scale and text size, and lets a row of five through', () => {
    expect(smallStep(deck, 0, row(40), slide)).toEqual({ step: 1, title: 'All forty', scale: 0.14, text: 1.9 });
    expect(smallStep(deck, 1, row(20), slide)).toMatchObject({ step: 2, title: '' });
    expect(smallStep(deck, 0, row(5), slide)).toBeNull();
    expect(smallStep(deck, 0, null, slide)).toBeNull();
  });

  it('draws the line at MIN_SCALE', () => {
    const at = (scale: number) => ({ x: 0, y: 0, width: 1824 / scale, height: 10 });
    expect(smallStep(deck, 0, at(MIN_SCALE), slide)).toBeNull();
    expect(smallStep(deck, 0, at(MIN_SCALE - 0.01), slide)).not.toBeNull();
  });
});

describe('a board with no cards', () => {
  const empty = JSON.parse(fs.readFileSync(path.join(__dirname, '../../../../test/fixtures/empty.json'), 'utf8')) as Board;

  it('lays out into no nodes, a layout that is done rather than one still running', async () => {
    expect((await layout(empty, {}, 'x')).nodes).toEqual([]);
  });

  it('is walked like any board and reports nothing to fix', async () => {
    const walked: (number | null)[] = [];
    const page: CheckPage = {
      goTo: view => walked.push(view), settle: async () => {}, measure: () => new Map(), bounds: () => null,
      size: () => ({ width: 1920, height: 1200 }),
    };
    expect(await checkBoard(empty, page)).toEqual({ views: 1, problems: [], small: [] });
    expect(walked).toEqual([null]);
  });
});
