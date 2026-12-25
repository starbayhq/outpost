import type { LayerName } from '../../data/handbook';

export interface FigureProps {
  id: string;
  title: string;
}

export interface Lane {
  id: string;
  label: string;
  layer: LayerName;
  sub?: string;
}

export interface Step {
  from: string;
  to: string;
  label: string;
  title: string;
  body: string;
  kind?: 'call' | 'reply' | 'event' | 'self' | 'store';
  code?: { lang?: string; text: string; file?: string };
  note?: string;
}

export interface WalkthroughProps extends FigureProps {
  lanes: Lane[];
  steps?: Step[];
  scenarios?: { id: string; label: string; steps: Step[] }[];
}

export type RegionKind = 'machine' | 'process' | 'folder' | 'file' | 'service' | 'network' | 'container' | 'person';
export interface Region {
  id: string;
  label: string;
  tag?: string;
  kind?: RegionKind;
  layer?: LayerName;
  path?: string;
  body?: string;
  children?: Region[];
  row?: boolean;
}

export interface ExplorerProps extends FigureProps {
  root: Region;
  relations?: { from: string; to: string; label: string }[];
  start?: string;
}

export interface TreeNode {
  name: string;
  kind?: 'dir' | 'file';
  note?: string;
  body?: string;
  layer?: LayerName;
  open?: boolean;
  children?: TreeNode[];
}

export interface FileTreeProps extends FigureProps {
  root: TreeNode[];
}

export interface AnatomyPart {
  text: string;
  id?: string;
  label?: string;
  body?: string;
}

export interface AnatomyProps extends FigureProps {
  lang?: string;
  parts: AnatomyPart[];
  source?: { file: string };
}

export type Tone = 'yes' | 'no' | 'partial' | 'warn';
export type Cell = string | { text: string; tone: Tone };
export interface CompareProps extends FigureProps {
  columns: (Omit<Lane, 'layer'> & { layer?: LayerName })[];
  rows: { label: string; group?: string; cells: Record<string, Cell>; tags?: string[] }[];
  filters?: { id: string; label: string }[];
}

export interface QuizProps {
  id?: string;
  title?: string;
  questions: { q: string; options: string[]; answer: number; why: string }[];
}
