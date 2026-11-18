import type { Rollout, RolloutInstance } from '@lfm/contracts';
import { describe, expect, it } from 'vitest';
import { place, summary, underWay } from './rollouts.ts';

const at = (state: RolloutInstance['state'], more: Partial<RolloutInstance> = {}): RolloutInstance => ({
  server_id: 'gpu-1', state, rotation: 'in', sessions: 0, moving_ms: 0, ...more,
});
const rollout = (...instances: RolloutInstance[]): Rollout => ({ deployment_id: 'chat', instances });

describe('a rollout', () => {
  it('says how many instances run the spec and are back in rotation', () => {
    expect(summary(rollout())).toBe('No server runs it');
    expect(summary(rollout(at('done')))).toBe('1 of 1 done');
    expect(summary(rollout(at('done'), at('testing'), at('waiting'), at('not_in_rotation')))).toBe('1 of 4 done');
  });

  it('words where each of the others is', () => {
    expect(place(at('draining', { rotation: 'out', sessions: 2, moving_ms: 185_000 }))).toBe('finishing 2 sessions, for 3 min');
    expect(place(at('draining', { rotation: 'out', sessions: 1, moving_ms: 5_000 }))).toBe('finishing 1 session, for 0 min');
    expect(place(at('testing', { rotation: 'probation', moving_ms: 899_000 }))).toBe('waiting for its test, for 14 min of 15');
    expect(place(at('not_in_rotation', { rotation: 'out' }))).toBe('on this spec, out of rotation');
    expect(place(at('not_in_rotation', { rotation: 'probation' }))).toBe('on this spec, on probation');
    expect(place(at('held'))).toBe('held: release it to move it');
    expect(place(at('waiting'))).toBe('waiting its turn');
  });

  it('is under way while an instance waits, finishes its sessions or waits for its test', () => {
    expect(underWay([rollout(at('done'), at('held'), at('not_in_rotation')), rollout()])).toBe(false);
    for (const state of ['waiting', 'draining', 'testing'] as const) {
      expect(underWay([rollout(at('done')), rollout(at(state))])).toBe(true);
    }
    expect(underWay(undefined)).toBe(false);
  });
});
