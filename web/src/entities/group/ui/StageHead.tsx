import { memo } from 'react';
import type { NodeProps } from '@xyflow/react';
import './zone.css';

export type StageHeadData = { label: string };

/** The header of a lanes board's column (`stages:`): a stage's name over the cards with that step. */
export const StageHead = memo(function StageHead({ data }: NodeProps & { data: StageHeadData }) {
  return <div className="stagehead">{data.label}</div>;
});
