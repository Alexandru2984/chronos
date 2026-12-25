import { describe, expect, it } from 'vitest';
import {
  deriveRelationshipStatus,
  formatInt,
  formatPercentDiff,
  formatSignedDiff,
  shortHash,
  slugifyKey,
} from './format';

describe('format utilities', () => {
  it('formats integers and signed diffs', () => {
    expect(formatInt(123456)).toBe('123,456');
    expect(formatSignedDiff(25)).toBe('+25');
    expect(formatSignedDiff(-10)).toBe('-10');
    expect(formatSignedDiff(0)).toBe('0');
  });

  it('never renders NaN or Infinity for zero denominators', () => {
    expect(formatPercentDiff(null)).toBe('N/A');
    expect(formatPercentDiff(undefined)).toBe('N/A');
    expect(formatPercentDiff(Number.NaN)).toBe('N/A');
    expect(formatPercentDiff(Number.POSITIVE_INFINITY)).toBe('N/A');
    expect(formatPercentDiff(25.5)).toBe('+25.50%');
    expect(formatPercentDiff(-12.34)).toBe('-12.34%');
  });

  it('slugifies stable entity keys cleanly', () => {
    expect(slugifyKey('Aurelia Accord!')).toBe('aurelia-accord-');
    expect(slugifyKey('   Sol_1  ')).toBe('sol_1');
    expect(slugifyKey('!!!')).toBe('entity-1');
  });

  it('derives diplomatic relationship statuses across score boundaries', () => {
    expect(deriveRelationshipStatus(80)).toBe('allied');
    expect(deriveRelationshipStatus(25)).toBe('cooperative');
    expect(deriveRelationshipStatus(0)).toBe('neutral');
    expect(deriveRelationshipStatus(-30)).toBe('tense');
    expect(deriveRelationshipStatus(-80)).toBe('hostile');
  });

  it('shortens SHA-256 hashes safely', () => {
    expect(shortHash('abcdef1234567890')).toBe('abcdef123456');
    expect(shortHash(undefined)).toBe('—');
  });
});
