// A rollout, worded for the operator: a change to a deployment's spec reaches
// its instances a few at a time, and each is somewhere on the way.
import type { Rollout, RolloutInstance } from '@lfm/contracts';

/** How many of a deployment's instances run its spec and are back in rotation. */
export function summary(r: Rollout): string {
  const n = r.instances.length;
  if (n === 0) {
    return 'No server runs it';
  }
  return `${String(r.instances.filter((in_) => in_.state === 'done').length)} of ${String(n)} done`;
}

/** Where a rollout has an instance that is not done. */
export function place(i: RolloutInstance): string {
  const minutes = String(Math.floor(i.moving_ms / 60_000));
  switch (i.state) {
    case 'draining':
      return `finishing ${String(i.sessions)} session${i.sessions === 1 ? '' : 's'}, for ${minutes} min`;
    case 'testing':
      // A rollout gives an instance 15 minutes to pass its test, then moves on.
      return `waiting for its test, for ${minutes} min of 15`;
    case 'not_in_rotation':
      return `on this spec, ${i.rotation === 'probation' ? 'on probation' : 'out of rotation'}`;
    case 'held':
      return 'held: release it to move it';
    case 'waiting':
      return 'waiting its turn';
    case 'done':
      return 'done';
  }
}

/** Whether any instance is on its way: such a rollout changes without the operator. */
export function underWay(rollouts: readonly Rollout[] | undefined): boolean {
  return (rollouts ?? []).some((r) => r.instances.some((i) => i.state === 'waiting' || i.state === 'draining' || i.state === 'testing'));
}
