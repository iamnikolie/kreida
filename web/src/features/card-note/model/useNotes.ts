import { useCallback, useEffect, useMemo, useState } from 'react';
import type { BoardResp } from '@entities/board';
import { useApi, type Note } from '@shared/api';
import { useMode } from '@shared/lib';

/** What a draft is about, fixed when it is opened: the card ('' = the whole board) and the presentation step then (see noteStep). */
export interface NoteDraft { node: string; step?: number }

export interface Notes {
  /** The page takes notes: the editor, or a kreida cloud link that takes comments. */
  can: boolean;
  /** The notes the page shows: the board's open ones (the editor), the holder's own thread (a cloud link). */
  list: Note[];
  /** Open notes per card id ('' = the whole board). */
  open: Map<string, number>;
  /** Writes one about the draft's card, with the step the draft was opened on; resolves to an error text, or null. */
  add(draft: NoteDraft, text: string): Promise<string | null>;
}

/** The step a note remembers: the presentation's current step as the page numbers it (first step 1), or none. */
export function noteStep(presenting: boolean, step: number | null): number | undefined {
  return presenting && step != null ? step + 1 : undefined;
}

/** What the page posts for a note: `step` only when there is one, so a note outside a presentation has no step key. */
export function noteBody(node: string, text: string, step?: number): { node: string; text: string; step?: number } {
  return step ? { node, text, step } : { node, text };
}

/**
 * Notes for the agent. A note never touches the board file: the server keeps it next to the board and the agent reads it
 * with `kreida inbox`. Re-read whenever the board's response changes (the server's event for a new note brings one).
 * A headless render shows none. In the editor a note carries the step its draft was opened on, never the one on show when it
 * is sent (the presentation can move while the composer is open); a cloud comment carries none.
 */
export function useNotes(name: string | null, resp: BoardResp | null): Notes {
  const { mode, capture } = useMode();
  const api = useApi();
  const can = !capture && !!name && (mode === 'editor' || (mode === 'share' && resp?.comments === true));
  const [list, setList] = useState<Note[]>([]);
  useEffect(() => {
    if (!can || !name) { setList([]); return; }
    let on = true;
    api.notes(name).then(ns => { if (on) setList(Array.isArray(ns) ? ns : []); }).catch(() => {});
    return () => { on = false; };
  }, [api, can, name, resp]);
  const open = useMemo(() => {
    const m = new Map<string, number>();
    for (const n of list) if (!n.resolved) m.set(n.node, (m.get(n.node) ?? 0) + 1);
    return m;
  }, [list]);
  const add = useCallback(async (draft: NoteDraft, text: string) => {
    if (!name) return null;
    const err = await api.addNote(name, noteBody(draft.node, text, mode === 'editor' ? draft.step : undefined));
    if (err == null) setList(await api.notes(name).catch(() => list));
    return err;
  }, [api, name, list, mode]);
  return { can, list, open, add };
}
