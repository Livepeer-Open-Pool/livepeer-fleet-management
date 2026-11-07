import { http } from '@gyral/http';
import { initial, inputsFor, step } from '@gyral/testing';
import { describe, expect, it } from 'vitest';
import type { Payout } from '@lfm/contracts';
import { PoolPayout, type OneMsg, type OneState } from './payouts.ts';

const spec = PoolPayout.spec;
const props = {
  ctx: { regions: [{ id: 'eu-west', name: 'EU West', api: 'https://eu-west.pool.example' }], token: 'tok' },
  at: { region: 'eu-west', id: '2026-10-26' },
};
const run = (s: OneState, m: OneMsg) => step(spec, s, m, props);
const requests = (commands: Parameters<typeof inputsFor>[0]) => inputsFor(commands, http);

const payout = (state: 'included' | 'excluded'): Payout => ({
  window_start: '2026-10-26T00:00:00Z', status: 'waiting', payable_wei: '42500000000000000',
  paying_wei: state === 'included' ? '42500000000000000' : '0', created_at: '2026-11-02T00:10:00Z', approved_at: '', approved_by: '',
  paid_at: '', problem: '',
  lines: [{
    owner_id: 'member:5b0e7d2a91c4', member_id: '5b0e7d2a91c4', display_name: 'Alice', address: `0x${'8'.repeat(40)}`,
    amount_wei: '42500000000000000', state, reason: '', set_by_operator: false, payment: 'none', tx_hash: '', problem: '',
  }],
});

const loaded = (): OneState => run(initial(spec, props).state, { _tag: 'Got', payout: payout('included') }).state;

describe('a line ticked or unticked', () => {
  it('asks the pool, and shows the tick as made until it answers', () => {
    const asked = run(loaded(), { _tag: 'Decide', owner: 'member:5b0e7d2a91c4', included: false });
    expect(asked.state.pending).toEqual({ 'member:5b0e7d2a91c4': false });
    expect(requests(asked.commands)).toEqual([
      expect.objectContaining({
        url: 'https://eu-west.pool.example/v1/payouts/2026-10-26/lines/member%3A5b0e7d2a91c4', method: 'PUT', body: { included: false },
      }),
    ]);
  });

  it('shows the payout the pool answers with', () => {
    const asked = run(loaded(), { _tag: 'Decide', owner: 'member:5b0e7d2a91c4', included: false }).state;
    const done = run(asked, { _tag: 'Decided', owner: 'member:5b0e7d2a91c4', payout: payout('excluded') });
    expect(done.state.pending).toEqual({});
    expect(done.state.payout['eu-west']).toEqual({ _tag: 'Answered', value: payout('excluded') });
  });

  it('goes back to what the pool holds when it refuses, and reads the payout again', () => {
    const asked = run(loaded(), { _tag: 'Decide', owner: 'member:5b0e7d2a91c4', included: false }).state;
    const refused = run(asked, { _tag: 'DecideFailed', owner: 'member:5b0e7d2a91c4', reason: 'The payout is approved already.', status: 409 });
    expect(refused.state.pending).toEqual({});
    expect(refused.state.error).toBe('The payout is approved already.');
    expect(requests(refused.commands)).toEqual([expect.objectContaining({ url: 'https://eu-west.pool.example/v1/payouts/2026-10-26', method: 'GET' })]);
  });

  it('takes no second tick on a line while the pool has not answered the first', () => {
    const asked = run(loaded(), { _tag: 'Decide', owner: 'member:5b0e7d2a91c4', included: false }).state;
    const again = run(asked, { _tag: 'Decide', owner: 'member:5b0e7d2a91c4', included: true });
    expect(again.commands).toEqual([]);
    expect(again.state.pending).toEqual({ 'member:5b0e7d2a91c4': false });
  });
});
