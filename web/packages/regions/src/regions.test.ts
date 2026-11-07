import { describe, expect, it } from 'vitest';
import { Region, eth, regionOf, txURL, unanswered, when } from './regions.ts';
import { fanOut, fanOutDone, fanOutFailed, names } from './fanout.ts';

const regions = [
  { id: 'us-east', name: 'US East', api: 'https://us-east.pool.example' },
  { id: 'eu-west', name: 'EU West', api: 'https://eu-west.pool.example' },
];

describe('amounts and times, for people', () => {
  it('shows wei as ETH, to six decimals, without trailing zeros', () => {
    expect(eth('42500000000000000')).toBe('0.0425 ETH');
    expect(eth('1500000000000000000')).toBe('1.5 ETH');
    expect(eth('0')).toBe('0 ETH');
    expect(eth('123456789012345678901')).toBe('123.456789 ETH');
  });

  it('shows a time the pool gave in UTC, and nothing for none', () => {
    expect(when('2026-11-07T16:28:41.123Z')).toBe('2026-11-07 16:28 UTC');
    expect(when('')).toBe('');
  });
});

describe('regions', () => {
  it('finds the region an address names, and none it does not know', () => {
    expect(regionOf(regions, '?region=eu-west')?.name).toBe('EU West');
    expect(regionOf(regions, '?region=mars')).toBeUndefined();
    expect(regionOf(regions, '')).toBeUndefined();
  });

  it('names each region that failed any question, with its first reason, in the regions’ order', () => {
    const a = { 'us-east': { _tag: 'Answered', value: 1 }, 'eu-west': { _tag: 'Failed', reason: 'EU West did not answer.' } } as const;
    const b = { 'us-east': { _tag: 'Failed', reason: 'US East answered 500.' }, 'eu-west': { _tag: 'Failed', reason: 'later' } } as const;
    expect(unanswered(regions, a, b).map(([r, why]) => [r.id, why])).toEqual([
      ['us-east', 'US East answered 500.'],
      ['eu-west', 'EU West did not answer.'],
    ]);
  });
});

describe('a change made in several regions', () => {
  it('names where it was done in a sentence', () => {
    expect(names(['US East'])).toBe('US East');
    expect(names(['US East', 'EU West'])).toBe('US East and EU West');
    expect(names(['A', 'B', 'C'])).toBe('A, B and C');
  });

  it('waits for every region, then knows where it was and was not done', () => {
    let f = fanOut('Saved', ['us-east', 'eu-west']);
    f = fanOutDone(f, 'eu-west');
    expect(f.waiting).toEqual(['us-east']);
    f = fanOutFailed(f, 'us-east', 'US East did not answer.');
    expect(f).toEqual({ what: 'Saved', waiting: [], done: ['eu-west'], failed: [['us-east', 'US East did not answer.']] });
  });
});

describe('a transaction, where people can look it up', () => {
  const hash = `0x${'c'.repeat(64)}`;
  it('is on the block explorer the region names, at the address it gives with {tx} for the hash', () => {
    const arbitrum = Region.parse({ id: 'us-east', name: 'US East', api: 'https://us-east.pool.example', tx_url: 'https://arbiscan.io/tx/{tx}' });
    expect(txURL(arbitrum, hash)).toBe(`https://arbiscan.io/tx/${hash}`);
    expect(txURL(regions[0]!, hash)).toBeUndefined();
  });

  it('refuses an explorer that is not a web address with a place for the hash', () => {
    for (const tx_url of ['https://arbiscan.io/tx/', 'javascript:alert(1)//{tx}', 'arbiscan.io/tx/{tx}']) {
      expect(Region.safeParse({ ...regions[0], tx_url }).success, tx_url).toBe(false);
    }
  });
});
