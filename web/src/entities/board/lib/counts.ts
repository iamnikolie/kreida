import type { Board } from '@shared/api';

/** What a group's cards name (`counts: true` on the group): distinct agents and people, and gap cards. */
export interface Counts { agents: number; people: number; gaps: number }

/** The counts of group `id`, over every card inside it at any depth; undefined when the group does not ask for them. */
export function countsOf(b: Board, id: string): Counts | undefined {
  const groups = new Map(b.groups.map(g => [g.id, g]));
  if (!groups.get(id)?.counts) return undefined;
  const inside = (g: string | null): boolean => { for (let i = 0; g && i <= groups.size; i++) { if (g === id) return true; g = groups.get(g)?.parent ?? null; } return false; };
  const agents = new Set<string>(), people = new Set<string>();
  let gaps = 0;
  for (const n of b.nodes) {
    if (!inside(n.group)) continue;
    if (n.kind === 'gap') gaps++;
    for (const c of n.who ?? []) (c.kind === 'agent' ? agents : people).add(c.name);
  }
  return { agents: agents.size, people: people.size, gaps };
}

/** The extra height a zone's header takes for its counts line (`.zone .zc`). */
export const COUNTS_LINE = 16;
