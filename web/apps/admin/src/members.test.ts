import { http } from '@gyral/http';
import { initial, inputsFor, step } from '@gyral/testing';
import { describe, expect, it } from 'vitest';
import type { Deployment, Member, MemberServer } from '@lfm/contracts';
import { PoolMember, type OneMsg, type OneState } from './members.ts';

const spec = PoolMember.spec;
const api = 'https://us-east.pool.example';
const props = {
  ctx: { regions: [{ id: 'us-east', name: 'US East', api }], token: 'tok' },
  at: { region: 'us-east', id: '5b0e7d2a91c4' },
};
const run = (s: OneState, m: OneMsg) => step(spec, s, m, props);
const requests = (commands: Parameters<typeof inputsFor>[0]) => inputsFor(commands, http);

const big: MemberServer = {
  id: '5b0e7d2a91c4-1', label: 'big', gpus: [{ model: 'NVIDIA RTX 4090', count: 2 }], deployments: ['chat'], capacities: [{ deployment_id: 'chat', capacity: 4 }], registration: 'registered',
  problem: '',
};
const alice: Member = {
  id: '5b0e7d2a91c4', address: `0x${'8'.repeat(40)}`, display_name: 'Alice', status: 'active', reason: '', standing_applied: true,
  created_at: '2026-11-01T10:00:00Z', servers: [big],
};
const deployment = (id: string): Deployment => ({
  id, capability: id, image: `registry.example.com/${id}@sha256:${'a'.repeat(64)}`, command: [], env: [], port: 8000, gpus: '1',
  shm_size: '', cache_path: '', mode: 'single-shot', capacity: 1, price_usd: '0.001', price_unit: 'request', events_path: '', envelope: '',
});

const loaded = (): OneState => run(initial(spec, props).state, { _tag: 'Got', member: alice }).state;

describe('changing what a member’s server runs', () => {
  it('starts from what it runs, and asks the region for its deployments', () => {
    const started = run(loaded(), { _tag: 'StartMove', server: big.id });
    expect(started.state.moving).toEqual({ server: big, chosen: ['chat'], caps: { chat: 4 } });
    expect(requests(started.commands)).toEqual([expect.objectContaining({ url: `${api}/fleet/v1/deployments`, method: 'GET' })]);
  });

  it('sends what the operator chose, and reads the member again once the pool has it', () => {
    let s = run(loaded(), { _tag: 'StartMove', server: big.id }).state;
    s = run(s, { _tag: 'DeploymentsListed', deployments: [deployment('chat'), deployment('image')] }).state;
    s = run(s, { _tag: 'Choose', deployment: 'chat', checked: false }).state;
    s = run(s, { _tag: 'Choose', deployment: 'image', checked: true }).state;
    const moving = run(s, { _tag: 'Move' });
    expect(moving.state.busy).toBe(true);
    expect(requests(moving.commands)).toEqual([
      expect.objectContaining({
        url: `${api}/v1/members/5b0e7d2a91c4/servers/5b0e7d2a91c4-1/deployments`, method: 'PUT', body: { deployments: ['image'], capacities: [] },
      }),
    ]);
    const moved = run(moving.state, { _tag: 'Moved' });
    expect(moved.state.moving).toBeUndefined();
    expect(requests(moved.commands)).toEqual([expect.objectContaining({ url: `${api}/v1/members/5b0e7d2a91c4`, method: 'GET' })]);
  });

  it('says why the pool refused, and keeps the choice to change', () => {
    let s = run(loaded(), { _tag: 'StartMove', server: big.id }).state;
    s = run(s, { _tag: 'Move' }).state;
    const refused = run(s, { _tag: 'MoveFailed', reason: 'fleet control has no deployment chat', status: 400 });
    expect(refused.state).toMatchObject({ busy: false, error: 'fleet control has no deployment chat', moving: { chosen: ['chat'] } });
  });

  it('caps the instances it runs, and sends only the caps of what it runs', () => {
    let s = run(loaded(), { _tag: 'StartMove', server: big.id }).state;
    s = run(s, { _tag: 'DeploymentsListed', deployments: [deployment('chat'), deployment('image')] }).state;
    s = run(s, { _tag: 'Choose', deployment: 'image', checked: true }).state;
    s = run(s, { _tag: 'CapEdited', deployment: 'image', value: '2' }).state;
    s = run(s, { _tag: 'CapEdited', deployment: 'chat', value: '' }).state; // its deployment's capacity again
    expect(s.moving?.caps).toEqual({ image: 2 });
    s = run(s, { _tag: 'Choose', deployment: 'image', checked: false }).state;
    const moving = run(s, { _tag: 'Move' });
    expect(requests(moving.commands)).toEqual([expect.objectContaining({ body: { deployments: ['chat'], capacities: [] } })]);
  });
});
