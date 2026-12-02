// A note draft keeps the presentation step it was opened on: the presentation can move while the composer is open
// (Tab out of the text, then ← or Home), and the note still names the step its card and text belong to.
import { afterEach, describe, expect, it, vi } from 'vitest';
import { renderToStaticMarkup } from 'react-dom/server';
import { ApiContext, createApi, type BoardResp } from '@shared/api';
import { ModeContext, detectMode } from '@shared/lib';
import { noteStep, useNotes, type NoteTarget, type Notes } from '@features/card-note';

// The page's notes as BoardPage mounts them at a given address, and the body of the note it posts.
async function send(search: string, draft: NoteTarget): Promise<Record<string, unknown>> {
  const fetch = vi.fn().mockResolvedValueOnce({ ok: true }).mockResolvedValueOnce({ json: async () => [] });
  vi.stubGlobal('fetch', fetch);
  const mode = detectMode({ pathname: '/', search }, {});
  let notes: Notes | undefined;
  function Page() { notes = useNotes(mode.board, { comments: false } as BoardResp); return null; }
  renderToStaticMarkup(<ModeContext value={mode}><ApiContext value={createApi(mode)}><Page /></ApiContext></ModeContext>);
  expect(await notes!.add(draft, 'make it red')).toBeNull();
  expect(fetch.mock.calls[0][0]).toBe('/api/boards/deck/notes');
  return JSON.parse(fetch.mock.calls[0][1].body);
}

// What BoardPage puts into the composer when a card is right-clicked: the step on show then (index 1 = step 2).
const open = (presenting: boolean, step: number | null): NoteTarget => ({ node: 'b', label: 'Beta', x: 0, y: 0, step: noteStep(presenting, step) });

afterEach(() => vi.unstubAllGlobals());

describe('a note draft', () => {
  it.each([
    ['step 1', '?b=deck&present&step=1'],
    ['the overview', '?b=deck&present'],
    ['Home, out of the presentation', '?b=deck'],
  ])('opened on step 2 is sent with step 2 after a move to %s', async (_, now) => {
    const draft = open(true, 1);
    expect(await send(now, draft)).toEqual({ node: 'b', text: 'make it red', step: 2 });
  });

  it('opened outside a presentation is sent without a step even if a presentation starts before Send', async () => {
    const draft = open(false, null);
    expect(await send('?b=deck&present&step=2', draft)).toEqual({ node: 'b', text: 'make it red' });
  });
});
