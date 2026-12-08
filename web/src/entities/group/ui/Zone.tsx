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

export const Zone = memo(function Zone({ id, data, width = 0, height = 0, positionAbsoluteX }: NodeProps & { data: ZoneData }) {
  const [inPos, outPos] = SIDES[data.pdir]; // edges to a group come from its parent's flow
  // On a phone the label and the counts line sit on one line over the part of the group on the screen (labelPlace).
  // A string key: a pan re-renders a group only when that place changes; never off a phone or on a lane (no label there).
  const phone = usePhone() && !data.lane;
  const side = useMemo(() => { const i = phone ? safeInsets() : null; return { left: LABEL_EDGE + (i?.left ?? 0), right: LABEL_EDGE + (i?.right ?? 0) }; }, [phone]);
  const zl = useRef<HTMLButtonElement & HTMLDivElement>(null), zc = useRef<HTMLDivElement>(null);
  const [labelW, setLabelW] = useState(0);
  const key = useStore(s => {
    if (!phone) return '';
    const p = labelPlace(width, positionAbsoluteX, s.transform, s.width, labelW, side);
    return `${Math.round(p.at)}${p.hide ? ' hide' : ''}`;
  });
  const place: CSSProperties | undefined = key ? {
    left: parseInt(key), right: 'auto', width: 'max-content', whiteSpace: 'nowrap', transform: 'translateX(-50%)',
    visibility: key.endsWith('hide') ? 'hidden' : undefined,
  } : undefined;
  const { fold } = useBoardActions();
  const t = useBoardT();
  const folds = data.foldable && !data.lane && fold;
  const c = data.counts;
  const counts = c ? [c.agents && t.tn('counts.agents', c.agents), c.people && t.tn('counts.people', c.people), c.gaps && <b key="g">{t.tn('counts.gaps', c.gaps)}</b>]
    .filter(Boolean).flatMap((x, i) => (i ? [' · ', x] : [x])) : [];
  // The one-line width of the label (and the counts line), in flow px: a phone places them at their natural width.
  const countsText = c ? `${c.agents} ${c.people} ${c.gaps}` : '';
  useLayoutEffect(() => {
    if (!phone) return;
    const w = Math.ceil(Math.max(zl.current?.offsetWidth ?? 0, zc.current?.offsetWidth ?? 0));
    if (w !== labelW) setLabelW(w);
  }, [phone, data.label, countsText, labelW, key]);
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
