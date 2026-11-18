import { http } from '@gyral/http';
import { initial, inputsFor, outputsIn, step } from '@gyral/testing';
import type { OperatorAccount } from '@lfm/contracts';
import { describe, expect, it } from 'vitest';
import { FleetOperators, type State } from './operators.ts';

const spec = FleetOperators.spec;
const api = 'https://fleet.example.com';
const props = { session: { api, token: 'tok' } };
const requests = (commands: Parameters<typeof inputsFor>[0]) => inputsFor(commands, http);
const alice: OperatorAccount = { name: 'alice', created_at: '2026-11-18T10:00:00Z' };
const bob: OperatorAccount = { name: 'bob', created_at: '2026-11-18T11:00:00Z' };

/** The page as the owner, or as a named operator, sees it, with alice and bob listed. */
const listed = (owner = true): State => {
  let s = initial(spec, props).state;
  s = step(spec, s, { _tag: 'Known', me: { name: owner ? 'owner' : 'alice', owner } }, props).state;
  return step(spec, s, { _tag: 'Listed', operators: [alice, bob] }, props).state;
};

describe('operators', () => {
  it('asks who is signed in and who the operators are', () => {
    expect(requests(initial(spec, props).commands).map((r) => r.url)).toEqual([`${api}/v1/whoami`, `${api}/v1/operators`]);
  });

  it('tells the shell when fleet control no longer knows the token', () => {
    const out = step(spec, listed(), { _tag: 'ListFailed', reason: 'Fleet control does not know this token.', status: 401 }, props);
    expect(outputsIn(out.commands, FleetOperators)).toEqual([{ _tag: 'Unauthorized' }]);
    expect(step(spec, listed(), { _tag: 'ListFailed', reason: 'Fleet control could not be reached.', status: 0 }, props).state.listError)
      .toBe('Fleet control could not be reached.');
  });

  it('adds an operator and shows their token once', () => {
    let s = step(spec, listed(), { _tag: 'NameEdited', value: ' carol ' }, props).state;
    const adding = step(spec, s, { _tag: 'Add' }, props);
    expect(requests(adding.commands)).toEqual([
      expect.objectContaining({ url: `${api}/v1/operators`, method: 'POST', body: { name: 'carol' } }),
    ]);
    expect(adding.state.add.busy).toBe(true);
    expect(step(spec, adding.state, { _tag: 'Add' }, props).commands).toEqual([]);
    const carol = { name: 'carol', created_at: '2026-11-18T12:00:00Z' };
    const added = step(spec, adding.state, { _tag: 'Added', issued: { operator: carol, token: 'c'.repeat(64) } }, props);
    expect(added.state.issued?.token).toBe('c'.repeat(64));
    expect(added.state.add).toEqual({ name: '', busy: false, error: undefined });
    expect(requests(added.commands).map((r) => r.url)).toEqual([`${api}/v1/operators`]);
    s = step(spec, added.state, { _tag: 'Dismiss' }, props).state;
    expect(s.issued).toBeUndefined();
  });

  it('keeps the name as typed when fleet control refuses it, saying why', () => {
    let s = step(spec, listed(), { _tag: 'NameEdited', value: 'alice' }, props).state;
    s = step(spec, s, { _tag: 'Add' }, props).state;
    const refused = step(spec, s, { _tag: 'AddFailed', reason: 'an operator already has this name', status: 409 }, props);
    expect(refused.state.add).toEqual({ name: 'alice', busy: false, error: 'an operator already has this name' });
  });

  it('asks before it removes an operator, then removes them and lists the rest', () => {
    expect(step(spec, listed(), { _tag: 'Remove' }, props).commands).toEqual([]);
    const asked = step(spec, listed(), { _tag: 'AskRemove', name: 'alice' }, props);
    expect(asked.commands).toEqual([]);
    expect(asked.state.removing).toEqual({ name: 'alice', busy: false, error: undefined });
    expect(step(spec, asked.state, { _tag: 'KeepThem' }, props).state.removing).toBeUndefined();
    const removing = step(spec, asked.state, { _tag: 'Remove' }, props);
    expect(requests(removing.commands)).toEqual([expect.objectContaining({ url: `${api}/v1/operators/alice`, method: 'DELETE' })]);
    const removed = step(spec, removing.state, { _tag: 'Removed', name: 'alice' }, props);
    expect(removed.state.removing).toBeUndefined();
    expect(removed.state.notice).toBe('Removed alice: their token no longer works.');
    expect(requests(removed.commands).map((r) => r.url)).toEqual([`${api}/v1/operators`]);
  });

  it('says why fleet control would not remove one', () => {
    let s = step(spec, listed(), { _tag: 'AskRemove', name: 'alice' }, props).state;
    s = step(spec, s, { _tag: 'Remove' }, props).state;
    const refused = step(spec, s, { _tag: 'RemoveFailed', name: 'alice', reason: 'no operator has this name', status: 404 }, props);
    expect(refused.state.removing).toEqual({ name: 'alice', busy: false, error: 'no operator has this name' });
  });

  it('lets only the owner add and remove', () => {
    const named = listed(false);
    expect(step(spec, step(spec, named, { _tag: 'NameEdited', value: 'carol' }, props).state, { _tag: 'Add' }, props).commands).toEqual([]);
    expect(step(spec, named, { _tag: 'AskRemove', name: 'bob' }, props).state.removing).toBeUndefined();
  });
});
