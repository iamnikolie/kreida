import { memo, useLayoutEffect, useMemo, useRef, useState, type CSSProperties } from 'react';
import { Handle, useStore, type NodeProps } from '@xyflow/react';
import { ChevronDown } from 'lucide-react';
import type { Dir } from '@shared/api';
import { SIDES, safeInsets, useBoardActions, useBoardT, usePhone } from '@shared/lib';
import { RoughBox } from '@shared/ui';
import { countsTop, LABEL_EDGE, labelPlace, type LabelSize } from '../lib/labelPlace';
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
  if (mode === 'wrap') return { left: +a, right: +b };
  if (mode === 'hide') return { visibility: 'hidden' };
  return undefined;
}

/** An element's widths in layout (flow) px: on one line, and of its longest word (min-content); its place is put back. */
function sizeOf(el: HTMLElement): LabelSize {
  // overflow-wrap: normal for the read: a wrapped label breaks anywhere (zone.css), which would make min-content one letter
  const { width, whiteSpace, right, overflowWrap } = el.style;
  Object.assign(el.style, { width: 'max-content', whiteSpace: 'nowrap', right: 'auto', overflowWrap: 'normal' });
  const line = el.offsetWidth;
  Object.assign(el.style, { width: 'min-content', whiteSpace: 'normal' });
  const word = el.offsetWidth;
  Object.assign(el.style, { width, whiteSpace, right, overflowWrap });
  return { line, word };
}

export const Zone = memo(function Zone({ id, data, width = 0, height = 0, positionAbsoluteX }: NodeProps & { data: ZoneData }) {
  const [inPos, outPos] = SIDES[data.pdir]; // edges to a group come from its parent's flow
  // On a phone the label and the counts line sit over the part of the group on the screen, on one line when they fit
  // there, else wrapped inside it (labelPlace).
  // A string key: a pan re-renders a group only when that place changes; never off a phone or on a lane (no label there).
  const phone = usePhone() && !data.lane;
  const side = useMemo(() => { const i = phone ? safeInsets() : null; return { left: LABEL_EDGE + (i?.left ?? 0), right: LABEL_EDGE + (i?.right ?? 0) }; }, [phone]);
  const zl = useRef<HTMLButtonElement & HTMLDivElement>(null), zc = useRef<HTMLDivElement>(null);
  const [size, setSize] = useState<LabelSize>({ line: 0, word: 0 });
  const key = useStore(s => {
    const p = phone ? labelPlace(width, positionAbsoluteX, s.transform, s.width, size, side) : null;
    return !p ? '' : p.mode === 'line' ? `line ${Math.round(p.at)}` : p.mode === 'wrap' ? `wrap ${Math.round(p.left)} ${Math.round(p.right)}` : 'hide';
  });
  const place = placeStyle(key), wraps = key.startsWith('wrap');
  const [zcTop, setZcTop] = useState<number | null>(null);
  const { fold } = useBoardActions();
  const t = useBoardT();
  const folds = data.foldable && !data.lane && fold;
  const c = data.counts;
  const counts = c ? [c.agents && t.tn('counts.agents', c.agents), c.people && t.tn('counts.people', c.people), c.gaps && <b key="g">{t.tn('counts.gaps', c.gaps)}</b>]
    .filter(Boolean).flatMap((x, i) => (i ? [' · ', x] : [x])) : [];
  // The widths of the label (and the counts line) in flow px, whatever place they have now: a phone places them by them.
  const countsText = c ? `${c.agents} ${c.people} ${c.gaps}` : '';
  useLayoutEffect(() => {
    if (!phone) return;
    const measure = () => {
      const all = [zl.current, zc.current].flatMap(el => (el ? [sizeOf(el)] : []));
      const line = Math.ceil(Math.max(0, ...all.map(x => x.line))), word = Math.ceil(Math.max(0, ...all.map(x => x.word)));
      setSize(old => (old.line === line && old.word === word ? old : { line, word }));
    };
    measure();
    document.fonts?.ready.then(measure); // a web font that loads late changes the width
  }, [phone, data.label, countsText]);
  // A wrapped label is two lines tall: the counts line goes under it, not over its second line.
  useLayoutEffect(() => {
    const el = zl.current, top = wraps && el && zc.current ? countsTop(el.offsetTop + el.offsetHeight) : null;
    setZcTop(old => (old === top ? old : top));
  }, [wraps, key, size, countsText]);
  return (
    <div className={`zone ${data.kind ? `k-${data.kind}` : ''} ${data.lane ? 'lane' : ''} ${data.column ? 'column' : ''} ${data.band ? 'band' : ''}`}>
      {data.sketch && width > 0 && <RoughBox w={width} h={height} r={data.lane ? 16 : 22} id={id} dashed={data.kind === 'p2'} />}
      <Handle type="target" position={inPos} />
      {folds
        ? <button ref={zl} className={`zl fold nodrag${wraps ? ' wrap' : ''}`} title={t.t('fold.close')} style={place} onClick={() => folds(id)}><span className="zt">{data.label}</span><ChevronDown size={13} strokeWidth={2.4} /></button>
        : <div ref={zl} className={`zl${wraps ? ' wrap' : ''}`} title={wraps ? data.label : undefined} style={place}><span className="zt">{data.label}</span></div>}
      {counts.length > 0 && <div ref={zc} className={`zc${wraps ? ' wrap' : ''}`} style={zcTop == null ? place : { ...place, top: zcTop }}>{counts}</div>}
      <Handle type="source" position={outPos} />
    </div>
  );
});
