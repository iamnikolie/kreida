import { memo, useLayoutEffect, useMemo, useRef, useState, type CSSProperties } from 'react';
import { Handle, useStore, type NodeProps } from '@xyflow/react';
import { ChevronDown } from 'lucide-react';
import type { Dir } from '@shared/api';
import { SIDES, safeInsets, useBoardActions, useBoardT, usePhone } from '@shared/lib';
import { RoughBox } from '@shared/ui';
import { LABEL_EDGE, labelPlace } from '../lib/labelPlace';
import './zone.css';

export type ZoneData = {
  label: string; kind: string | null; dir: Dir; pdir: Dir; lane?: boolean; sketch?: boolean; /** Its header folds it into a tile. */ foldable?: boolean;
  /** A column of `layout: columns` or a band: the label is a stage's header. */
  column?: boolean; band?: boolean;
  /** How many agents, people and gaps its cards name (`counts: true`). */
  counts?: { agents: number; people: number; gaps: number };
};

/** The style of a label on a phone from labelPlace's key (see Zone); '' keeps the stylesheet's place over the whole group. */
function placeStyle(key: string): CSSProperties | undefined {
  const [mode, a, b] = key.split(' ');
  if (mode === 'line') return { left: +a, right: 'auto', width: 'max-content', whiteSpace: 'nowrap', transform: 'translateX(-50%)' };
  if (mode === 'wrap') return { left: +a, right: +b, overflowWrap: 'anywhere' };
  if (mode === 'hide') return { visibility: 'hidden' };
  return undefined;
}

/** An element's width on one line at its own width, in layout (flow) px; its place is put back as it was. */
function oneLine(el: HTMLElement): number {
  const { width, whiteSpace, right } = el.style;
  Object.assign(el.style, { width: 'max-content', whiteSpace: 'nowrap', right: 'auto' });
  const w = el.offsetWidth;
  Object.assign(el.style, { width, whiteSpace, right });
  return w;
}

export const Zone = memo(function Zone({ id, data, width = 0, height = 0, positionAbsoluteX }: NodeProps & { data: ZoneData }) {
  const [inPos, outPos] = SIDES[data.pdir]; // edges to a group come from its parent's flow
  // On a phone the label and the counts line sit over the part of the group on the screen, on one line when they fit
  // there, else wrapped inside it (labelPlace).
  // A string key: a pan re-renders a group only when that place changes; never off a phone or on a lane (no label there).
  const phone = usePhone() && !data.lane;
  const side = useMemo(() => { const i = phone ? safeInsets() : null; return { left: LABEL_EDGE + (i?.left ?? 0), right: LABEL_EDGE + (i?.right ?? 0) }; }, [phone]);
  const zl = useRef<HTMLButtonElement & HTMLDivElement>(null), zc = useRef<HTMLDivElement>(null);
  const [labelW, setLabelW] = useState(0);
  const key = useStore(s => {
    const p = phone ? labelPlace(width, positionAbsoluteX, s.transform, s.width, labelW, side) : null;
    return !p ? '' : p.mode === 'line' ? `line ${Math.round(p.at)}` : p.mode === 'wrap' ? `wrap ${Math.round(p.left)} ${Math.round(p.right)}` : 'hide';
  });
  const place = placeStyle(key);
  const { fold } = useBoardActions();
  const t = useBoardT();
  const folds = data.foldable && !data.lane && fold;
  const c = data.counts;
  const counts = c ? [c.agents && t.tn('counts.agents', c.agents), c.people && t.tn('counts.people', c.people), c.gaps && <b key="g">{t.tn('counts.gaps', c.gaps)}</b>]
    .filter(Boolean).flatMap((x, i) => (i ? [' · ', x] : [x])) : [];
  // The one-line width of the label (and the counts line) in flow px, whatever place they have now: a phone places them by it.
  const countsText = c ? `${c.agents} ${c.people} ${c.gaps}` : '';
  useLayoutEffect(() => {
    if (!phone) return;
    const measure = () => {
      const w = Math.ceil(Math.max(...[zl.current, zc.current].map(el => (el ? oneLine(el) : 0))));
      setLabelW(old => (old === w ? old : w));
    };
    measure();
    document.fonts?.ready.then(measure); // a web font that loads late changes the width
  }, [phone, data.label, countsText]);
  return (
    <div className={`zone ${data.kind ? `k-${data.kind}` : ''} ${data.lane ? 'lane' : ''} ${data.column ? 'column' : ''} ${data.band ? 'band' : ''}`}>
      {data.sketch && width > 0 && <RoughBox w={width} h={height} r={data.lane ? 16 : 22} id={id} dashed={data.kind === 'p2'} />}
      <Handle type="target" position={inPos} />
      {folds
        ? <button ref={zl} className="zl fold nodrag" title={t.t('fold.close')} style={place} onClick={() => folds(id)}>{data.label}<ChevronDown size={13} strokeWidth={2.4} /></button>
        : <div ref={zl} className="zl" style={place}>{data.label}</div>}
      {counts.length > 0 && <div ref={zc} className="zc" style={place}>{counts}</div>}
      <Handle type="source" position={outPos} />
    </div>
  );
});
