import { memo } from 'react';
import { Handle, useStore, type NodeProps } from '@xyflow/react';
import { ChevronDown } from 'lucide-react';
import type { Dir } from '@shared/api';
import { SIDES, useBoardActions, useBoardT, usePhone } from '@shared/lib';
import { RoughBox } from '@shared/ui';
import { labelSpan } from '../lib/labelSpan';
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
  // On a phone the label sits over the part of the group on the screen (labelSpan). A string key: a pan re-renders a
  // group only when that part changes, and never off a phone or on a lane (its label is hidden there).
  const phone = usePhone() && !data.lane;
  const span = useStore(s => {
    const r = phone ? labelSpan(width, positionAbsoluteX, s.transform, s.width) : null;
    return r ? `${r.left} ${r.right}` : '';
  });
  const [l, r] = span ? span.split(' ').map(Number) : [];
  const place = span ? { left: l, right: r } : undefined;
  const { fold } = useBoardActions();
  const t = useBoardT();
  const folds = data.foldable && !data.lane && fold;
  const c = data.counts;
  const counts = c ? [c.agents && t.tn('counts.agents', c.agents), c.people && t.tn('counts.people', c.people), c.gaps && <b key="g">{t.tn('counts.gaps', c.gaps)}</b>]
    .filter(Boolean).flatMap((x, i) => (i ? [' · ', x] : [x])) : [];
  return (
    <div className={`zone ${data.kind ? `k-${data.kind}` : ''} ${data.lane ? 'lane' : ''} ${data.column ? 'column' : ''} ${data.band ? 'band' : ''}`}>
      {data.sketch && width > 0 && <RoughBox w={width} h={height} r={data.lane ? 16 : 22} id={id} dashed={data.kind === 'p2'} />}
      <Handle type="target" position={inPos} />
      {folds
        ? <button className="zl fold nodrag" title={t.t('fold.close')} style={place} onClick={() => folds(id)}>{data.label}<ChevronDown size={13} strokeWidth={2.4} /></button>
        : <div className="zl" style={place}>{data.label}</div>}
      {counts.length > 0 && <div className="zc" style={place}>{counts}</div>}
      <Handle type="source" position={outPos} />
    </div>
  );
});
