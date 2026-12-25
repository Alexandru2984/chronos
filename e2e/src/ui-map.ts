import { readFileSync } from 'node:fs';
import type { Locator, Page } from '@playwright/test';
import { session } from './session.ts';

type Role = Parameters<Page['getByRole']>[0];

/** One way to find an element. Names are case-insensitive regular expressions. */
interface Candidate {
  role?: Role;
  name?: string;
  label?: string;
  placeholder?: string;
  text?: string;
  testId?: string;
  css?: string;
}

interface Step {
  goto?: string;
  open?: string;
  optional?: boolean;
}

export interface UiMap {
  uiMapSchemaVersion: '1.0.0';
  id: string;
  version: string;
  /** With a verified map, a control that cannot be found is a participant failure. */
  status: 'default' | 'verified' | 'synthetic';
  justification: string;
  /** `null` records that a reviewer confirmed the absence of a control. */
  elements: Record<string, Candidate[] | null>;
  pages: Record<string, Step[]>;
}

export const uiMap = JSON.parse(readFileSync(session.uiMapPath, 'utf-8')) as UiMap;

function pattern(source: string): RegExp {
  return new RegExp(source, 'i');
}

export function locate(root: Page | Locator, candidate: Candidate): Locator {
  if (candidate.role) {
    const name = candidate.name ? { name: pattern(candidate.name) } : {};
    return root.getByRole(candidate.role, name);
  }
  if (candidate.label) return root.getByLabel(pattern(candidate.label));
  if (candidate.placeholder) return root.getByPlaceholder(pattern(candidate.placeholder));
  if (candidate.testId) return root.getByTestId(candidate.testId);
  if (candidate.text) return root.getByText(pattern(candidate.text));
  if (candidate.css) return root.locator(candidate.css);
  throw new Error('empty candidate in the UI map');
}
