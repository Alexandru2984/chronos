import { readFileSync } from 'node:fs';

/** Written by the orchestrator (chronos_evaluator.browser) with mode 0600. */
export interface Session {
  baseUrl: string;
  runDirectory: string;
  uiMapPath: string;
  selectedChecks: string[];
  actionTimeoutMs: number;
  checkTimeoutMs: number;
  /** Credentials for verifying persisted effects through the API. */
  apiHeaders: Record<string, string>;
  account: Credentials;
  newAccount: Credentials;
  universe: SeededUniverse;
}

export interface Credentials {
  email: string;
  username: string;
  password: string;
}

export interface SeededUniverse {
  id: string;
  name: string;
  rootId: string;
  branchName: string;
  currentTick: number;
  inspectedTick: number;
  inspectedPopulation: number;
  universesPath: string;
  universePath: string;
  timelinesPath: string;
  timelinePath: string;
  currentTickPaths: string[];
}

const path = process.env.CHRONOS_E2E_SESSION;
if (!path) {
  throw new Error('The browser suite is run through `chronos-eval evaluate`');
}

export const session = JSON.parse(readFileSync(path, 'utf-8')) as Session;
