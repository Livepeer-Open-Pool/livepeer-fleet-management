import { describe, expect, it } from 'vitest';
import { combine } from './pool-leaderboard.ts';

const east = { id: 'us-east', name: 'US East', api: 'https://us-east.pool.example' };
const west = { id: 'eu-west', name: 'EU West', api: 'https://eu-west.pool.example' };
const alice = '0x8ba1f109551bD432803012645Ac136ddd64DBA72';
const bob = '0x5aAeb6053F3E94C9b9A09f33669435E7Ef1BeAed';
const leader = (name: string, address: string, wei: string, weeks = 1) => ({ display_name: name, address, earned_wei: wei, usage_usd: '1', weeks });

describe('the leaderboard across regions', () => {
  it('adds a member up across regions by the address they are paid at, exactly', () => {
    const rows = combine([
      [east, [leader('Alice', alice, '42500000000000000'), leader('Bob', bob, '50000000000000000')]],
      [west, [leader('Alice', alice.toLowerCase(), '42500000000000001', 2)]],
    ]);
    expect(rows).toEqual([
      { displayName: 'Alice', address: alice, earnedWei: '85000000000000001', regions: ['EU West', 'US East'], weeks: 3 },
      { displayName: 'Bob', address: bob, earnedWei: '50000000000000000', regions: ['US East'], weeks: 1 },
    ]);
  });

  it('ranks members who earned the same by name', () => {
    const rows = combine([[east, [leader('Zed', bob, '1'), leader('Ann', alice, '1')]]]);
    expect(rows.map((r) => r.displayName)).toEqual(['Ann', 'Zed']);
  });
});
