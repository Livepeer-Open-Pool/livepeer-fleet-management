import { describe, expect, it } from 'vitest';
import { fractionToPercent, percentToFraction } from './commission.ts';

describe('a commission, as the pool holds it and as the operator reads it', () => {
  it('reads a fraction as a percentage', () => {
    expect(fractionToPercent('0.15')).toBe('15');
    expect(fractionToPercent('0.125')).toBe('12.5');
    expect(fractionToPercent('0.1')).toBe('10');
    expect(fractionToPercent('0.05')).toBe('5');
    expect(fractionToPercent('0')).toBe('0');
    expect(fractionToPercent('0.000000000000000001')).toBe('0.0000000000000001');
  });

  it('turns a percentage below 100 into the fraction the pool takes, exactly', () => {
    expect(percentToFraction('15')).toBe('0.15');
    expect(percentToFraction(' 12.5 ')).toBe('0.125');
    expect(percentToFraction('5')).toBe('0.05');
    expect(percentToFraction('0')).toBe('0');
    expect(percentToFraction('0.0000000000000001')).toBe('0.000000000000000001');
  });

  it('refuses what is not a percentage below 100', () => {
    for (const bad of ['', '100', '-1', '1e2', '12,5', '15%', '0.00000000000000001']) {
      expect(percentToFraction(bad), bad).toBeUndefined();
    }
  });
});
