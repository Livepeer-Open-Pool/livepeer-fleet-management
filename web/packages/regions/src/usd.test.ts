import { describe, expect, it } from 'vitest';
import { usd } from './usd.ts';

describe('an amount in US dollars, as the pool gives it', () => {
  it('shows cents always, and smaller amounts as they are', () => {
    expect(usd('0.1')).toBe('$0.10');
    expect(usd('12')).toBe('$12.00');
    expect(usd('0.0005')).toBe('$0.0005');
    expect(usd('3.140')).toBe('$3.14');
    expect(usd('0')).toBe('$0.00');
  });

  it('shows what is not a decimal amount as it came', () => {
    expect(usd('')).toBe('');
  });
});
