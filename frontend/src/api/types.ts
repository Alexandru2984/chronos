// Mirrors the schemas in backend/openapi/openapi.yaml.

export interface User {
  id: string;
  email: string;
  displayName: string;
  createdAt: string;
}

export interface Session {
  user: User;
  csrfToken: string;
}

export interface Modifiers {
  food: number;
  energy: number;
  materials: number;
}

export interface Faction {
  key: string;
  name: string;
  description: string;
  population: number;
  food: number;
  energy: number;
  materials: number;
  technology: number;
  stability: number;
  productionModifiers: Modifiers;
  consumptionModifiers: Modifiers;
}

export type RelationshipStatus = 'cooperative' | 'neutral' | 'hostile';

export interface Relationship {
  source: string;
  target: string;
  score: number;
  status: RelationshipStatus;
}

export interface Params {
  foodProductionRate: number;
  foodConsumptionRate: number;
  energyProductionRate: number;
  energyConsumptionRate: number;
  materialsProductionRate: number;
  materialsConsumptionRate: number;
  populationGrowthBp: number;
  shortageDeclineBp: number;
  shortageStabilityPenalty: number;
  stabilityRecovery: number;
  technologyProductionBpPerLevel: number;
  productionVarianceBp: number;
  cooperationBonusBp: number;
  hostilityStabilityPenalty: number;
}

export type Operator = 'gt' | 'gte' | 'lt' | 'lte' | 'eq' | 'ne';
export type ConditionField =
  | 'population'
  | 'food'
  | 'energy'
  | 'materials'
  | 'technology'
  | 'stability'
  | 'tick'
  | 'relationship';

export interface Condition {
  and?: Condition[];
  or?: Condition[];
  field?: ConditionField;
  faction?: string;
  target?: string;
  operator?: Operator;
  value?: number;
}

export interface Action {
  parameter: keyof Params;
  operation: 'set' | 'add' | 'multiply';
  value: number;
}

export interface Rule {
  id: string;
  name: string;
  priority: number;
  appliesTo?: string;
  condition?: Condition;
  actions: Action[];
}

export interface Trigger {
  type: 'scheduled' | 'conditional';
  tick?: number;
  condition?: Condition;
  once?: boolean;
}

export type EffectType =
  | 'population'
  | 'food'
  | 'energy'
  | 'materials'
  | 'technology'
  | 'stability'
  | 'relationship';

export interface Effect {
  type: EffectType;
  faction?: string;
  source?: string;
  target?: string;
  delta: number;
}

export interface EventDefinition {
  id: string;
  name: string;
  description: string;
  trigger: Trigger;
  effects: Effect[];
  chanceBp: number;
}

export interface Definition {
  factions: Faction[];
  relationships: Relationship[];
  params: Params;
  rules: Rule[];
  events: EventDefinition[];
}

export type Role = 'owner' | 'viewer';

export interface Universe {
  id: string;
  name: string;
  description: string;
  seed: number;
  schemaVersion: number;
  revision: number;
  role: Role;
  ownerName: string;
  archivedAt: string | null;
  createdAt: string;
  updatedAt: string;
  factionCount: number;
  timelineCount: number;
  definition?: Definition;
}

export interface Share {
  userId: string;
  email: string;
  displayName: string;
  createdAt: string;
}

export interface Totals {
  population: number;
  food: number;
  energy: number;
  materials: number;
  technology: number;
  stability: number;
}

export interface FactionMeta {
  name: string;
  description: string;
}

export interface Timeline {
  id: string;
  universeId: string;
  parentId: string | null;
  forkTick: number;
  name: string;
  description: string;
  currentTick: number;
  status: 'active' | 'archived';
  seed: number;
  params: Params;
  createdAt: string;
  updatedAt: string;
  hash: string;
  totals: Totals;
  activeJobId: string | null;
  factions?: Record<string, FactionMeta>;
  rules?: Rule[];
  role?: Role;
}

export interface Job {
  id: string;
  timelineId: string;
  requestedTicks: number;
  startTick: number;
  targetTick: number;
  completedTicks: number;
  status: 'queued' | 'running' | 'succeeded' | 'failed' | 'cancelled';
  error: string;
  cancelRequested: boolean;
  createdAt: string;
  startedAt: string | null;
  finishedAt: string | null;
}

export interface FactionState {
  key: string;
  population: number;
  food: number;
  energy: number;
  materials: number;
  technology: number;
  stability: number;
  productionModifiers: Modifiers;
  consumptionModifiers: Modifiers;
}

export interface State {
  v: number;
  tick: number;
  factions: FactionState[];
  relationships: Relationship[];
  fired: string[];
  latched: string[];
}

export interface Change {
  faction?: string;
  source?: string;
  target?: string;
  field: string;
  before: number;
  after: number;
}

export interface Execution {
  tick: number;
  eventId: string;
  name: string;
  kind: 'scheduled' | 'conditional';
  changes: Change[];
}

export interface SnapshotSummary {
  tick: number;
  hash: string;
  totals: Totals;
  /** Present only when requested with factions=true. */
  factions?: FactionState[];
}

export interface SnapshotPage {
  currentTick: number;
  from: number;
  to: number;
  step: number;
  snapshots: SnapshotSummary[];
}

export interface Snapshot {
  tick: number;
  hash: string;
  totals: Totals;
  state: State;
  factions: Record<string, FactionMeta>;
  executions: Execution[];
}

export interface EventInfo extends EventDefinition {
  activeFrom: number;
  retiredAfter: number | null;
  timelineId: string;
  status: 'pending' | 'armed' | 'executed' | 'skipped' | 'cancelled';
  executionCount: number;
  lastExecutionTick: number | null;
}

export interface EventList {
  events: EventInfo[];
  history: Execution[];
}

export interface ReplayReport {
  verified: boolean;
  toTick: number;
  hash: string;
  storedHash: string;
  firstMismatchTick: number | null;
  eventLogMatches: boolean;
}

export interface ComparedTimeline {
  timeline: Timeline;
  tick: number;
  hash: string;
  totals: Totals;
  state: State;
  executionCount: number;
  executions: Execution[];
  series: SnapshotSummary[];
}

export interface MetricRow {
  faction: string;
  metric: string;
  values: (number | null)[];
  absolute: (number | null)[];
  percent: (number | null)[];
}

export interface Divergence {
  timelineId: string;
  commonAncestorId: string | null;
  lineageForkTick: number | null;
  firstDivergentTick: number | null;
  baselineEvents: Execution[];
  otherEvents: Execution[];
  paramChanges: { parameter: string; baseline: number; other: number }[];
  rulesOnlyBaseline: string[];
  rulesOnlyOther: string[];
  rulesChanged: string[];
  eventsOnlyBaseline: string[];
  eventsOnlyOther: string[];
  seedChanged: boolean;
}

export interface Comparison {
  timelines: ComparedTimeline[];
  factions: Record<string, FactionMeta>;
  metrics: MetricRow[];
  divergences: Divergence[];
}
