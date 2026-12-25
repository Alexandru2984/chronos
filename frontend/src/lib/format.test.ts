import { describe, expect, it } from 'vitest';
import { formatDeltaInt, formatNumber, formatPercent, formatSigned } from './format';

describe('formatting helpers', () => {
  it('formats numbers and signed values', () => {
    expect(formatNumber(1234567)).toBe('1,234,567');
    expect(formatNumber(null)).toBe('—');
    expect(formatSigned(5)).toBe('+5');
    expect(formatSigned(-5)).toBe('-5');
    expect(formatSigned(0)).toBe('0');
    expect(formatDeltaInt(null)).toBe('—');
  });

  it('renders undefined percentages safely instead of NaN', () => {
    expect(formatPercent(null)).toBe('—');
    expect(formatPercent(12.345)).toBe('+12.3%');
    expect(formatPercent(-0.5)).toBe('-0.5%');
    expect(formatPercent(Number.NaN)).toBe('—');
    expect(formatPercent(Number.POSITIVE_INFINITY)).toBe('—');
  });
});
