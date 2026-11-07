import { http } from '@gyral/http';
import { initial, inputsFor, step } from '@gyral/testing';
import type { Server } from '@lfm/contracts';
import { describe, expect, it } from 'vitest';
import { FleetConsole, parseAction, session, type State } from './console.ts';

const spec = FleetConsole.spec;
const api = 'https://fleet.example.com';

const server = (id: string): Server => ({
  id, owner_id: 'operator', deployments: ['chat'], retiring: false, relay_id: 'relay-1', sessions: 0,
  created_at: '2026-11-07T10:00:00Z',
  instances: [{ deployment_id: 'chat', rotation: 'probation', hold: false, reason: '', failures: 0, passes: 0, moving: false }],
});

/** The console with its config loaded and the operator signed in. */
const signedIn = (): State => ({ ...initial(spec).state, api, token: 'tok', servers: [server('gpu-1'), server('gpu-2')] });

const requests = (commands: Parameters<typeof inputsFor>[0]) => inputsFor(commands, http);

describe('signing in', () => {
  it('first finds fleet control in /config.json', () => {
    expect(requests(initial(spec).commands)).toEqual([expect.objectContaining({ url: '/config.json' })]);
  });

  it('asks fleet control whether it knows the token, and keeps the token when it does', () => {
    let s = step(spec, initial(spec).state, { _tag: 'ConfigLoaded', api }).state;
    s = step(spec, s, { _tag: 'TokenEdited', value: ' tok ' }).state;
    const asked = step(spec, s, { _tag: 'SignIn' });
    expect(asked.state.signIn.busy).toBe(true);
    expect(requests(asked.commands)).toEqual([
      expect.objectContaining({ url: `${api}/v1/servers`, method: 'GET', headers: { Authorization: 'Bearer tok' } }),
    ]);
    const done = step(spec, asked.state, { _tag: 'SignedIn', token: 'tok', servers: [server('gpu-1')] });
    expect(done.state.token).toBe('tok');
    expect(done.state.servers).toHaveLength(1);
    expect(inputsFor(done.commands, session)).toEqual([{ _tag: 'Write', key: 'session', value: { token: 'tok' } }]);
  });

  it('says why fleet control refused the token, and keeps nothing', () => {
    let s = step(spec, initial(spec).state, { _tag: 'ConfigLoaded', api }).state;
    s = step(spec, s, { _tag: 'TokenEdited', value: 'wrong' }).state;
    s = step(spec, s, { _tag: 'SignIn' }).state;
    const refused = step(spec, s, { _tag: 'SignInFailed', reason: 'Fleet control does not know this token.' });
    expect(refused.state.token).toBeUndefined();
    expect(refused.state.signIn).toEqual({ token: 'wrong', busy: false, error: 'Fleet control does not know this token.' });
    expect(refused.commands).toEqual([]);
  });

  it('uses a token kept from before, once it knows where fleet control is', () => {
    const kept = step(spec, initial(spec).state, {
      _tag: 'Kept', result: { _tag: 'StorageValue', key: 'session', entry: { found: true, value: { token: 'tok' } } },
    } as never);
    expect(requests(kept.commands)).toEqual([]);
    const loaded = step(spec, kept.state, { _tag: 'ConfigLoaded', api });
    expect(requests(loaded.commands)).toEqual([expect.objectContaining({ url: `${api}/v1/servers`, headers: { Authorization: 'Bearer tok' } })]);
  });

  it('signs out when fleet control no longer knows the token', () => {
    const out = step(spec, signedIn(), { _tag: 'ListFailed', reason: 'Fleet control does not know this token.', status: 401 });
    expect(out.state.token).toBeUndefined();
    expect(out.state.servers).toBeUndefined();
    expect(inputsFor(out.commands, session)).toEqual([{ _tag: 'Remove', key: 'session' }]);
  });
});

describe('servers', () => {
  it('adds a server and shows its credential once', () => {
    let s = signedIn();
    s = step(spec, s, { _tag: 'AddEdited', field: 'id', value: 'gpu-3' }).state;
    s = step(spec, s, { _tag: 'AddEdited', field: 'deployments', value: 'chat, live,' }).state;
    const adding = step(spec, s, { _tag: 'Add' });
    expect(requests(adding.commands)).toEqual([
      expect.objectContaining({
        url: `${api}/v1/servers`, method: 'POST',
        body: { id: 'gpu-3', owner_id: 'operator', deployments: ['chat', 'live'] },
      }),
    ]);
    const added = step(spec, adding.state, {
      _tag: 'Added', issued: { server: server('gpu-3'), credential: 'a'.repeat(64) },
    });
    expect(added.state.issued?.credential).toBe('a'.repeat(64));
    expect(added.state.add).toEqual({ id: '', owner: 'operator', deployments: '', busy: false, error: undefined });
    expect(requests(added.commands)).toEqual([expect.objectContaining({ url: `${api}/v1/servers`, method: 'GET' })]);
    expect(step(spec, added.state, { _tag: 'Dismiss' }).state.issued).toBeUndefined();
  });

  it('keeps the form as typed when fleet control refuses it, saying why', () => {
    let s = step(spec, signedIn(), { _tag: 'AddEdited', field: 'id', value: 'gpu-1' }).state;
    s = step(spec, s, { _tag: 'Add' }).state;
    const refused = step(spec, s, { _tag: 'AddFailed', reason: 'a server already has this id' });
    expect(refused.state.add).toEqual({ id: 'gpu-1', owner: 'operator', deployments: '', busy: false, error: 'a server already has this id' });
  });

  it("acts on one row at a time, without blocking another row", () => {
    const hold = step(spec, signedIn(), { _tag: 'Act', action: { _tag: 'Hold', server: 'gpu-1', deployment: 'chat', rotation: 'in' } });
    expect(requests(hold.commands)).toEqual([
      expect.objectContaining({ url: `${api}/v1/servers/gpu-1/instances/chat/hold`, method: 'PUT', body: { rotation: 'in', reason: '' } }),
    ]);
    expect(hold.state.busy).toEqual({ 'gpu-1': true });
    expect(step(spec, hold.state, { _tag: 'Act', action: { _tag: 'Retire', server: 'gpu-1' } }).commands).toEqual([]);
    const other = step(spec, hold.state, { _tag: 'Act', action: { _tag: 'Retire', server: 'gpu-2' } });
    expect(requests(other.commands)).toEqual([expect.objectContaining({ url: `${api}/v1/servers/gpu-2/retire`, method: 'POST' })]);

    const failed = step(spec, other.state, { _tag: 'ActFailed', server: 'gpu-2', reason: 'no server has this id' });
    expect(failed.state.busy).toEqual({ 'gpu-1': true });
    expect(failed.state.rowError).toEqual({ 'gpu-2': 'no server has this id' });
    const done = step(spec, failed.state, { _tag: 'Acted', server: 'gpu-1', issued: undefined });
    expect(done.state.busy).toEqual({});
    expect(requests(done.commands)).toEqual([expect.objectContaining({ url: `${api}/v1/servers`, method: 'GET' })]);
  });

  it('shows a replaced credential once', () => {
    const asked = step(spec, signedIn(), { _tag: 'Act', action: { _tag: 'NewCredential', server: 'gpu-1' } });
    expect(requests(asked.commands)).toEqual([expect.objectContaining({ url: `${api}/v1/servers/gpu-1/credential`, method: 'POST' })]);
    const done = step(spec, asked.state, { _tag: 'Acted', server: 'gpu-1', issued: { server: server('gpu-1'), credential: 'b'.repeat(64) } });
    expect(done.state.issued?.credential).toBe('b'.repeat(64));
  });
});

describe("a row's form", () => {
  const form = (fields: Record<string, string>) => {
    const data = new FormData();
    for (const [k, v] of Object.entries(fields)) data.set(k, v);
    return data;
  };
  it('names its action, server and instance', () => {
    expect(parseAction(form({ server: 'gpu-1', deployment: 'chat', action: 'out' }))).toEqual({ _tag: 'Hold', server: 'gpu-1', deployment: 'chat', rotation: 'out' });
    expect(parseAction(form({ server: 'gpu-1', deployment: 'chat', action: 'release' }))).toEqual({ _tag: 'Release', server: 'gpu-1', deployment: 'chat' });
    expect(parseAction(form({ server: 'gpu-1', deployment: '', action: 'retire' }))).toEqual({ _tag: 'Retire', server: 'gpu-1' });
    expect(parseAction(form({ server: 'gpu-1', deployment: '', action: 'in' }))).toBeUndefined();
    expect(parseAction(form({ server: '', deployment: 'chat', action: 'in' }))).toBeUndefined();
    expect(parseAction(form({ server: 'gpu-1', deployment: 'chat', action: 'launch' }))).toBeUndefined();
  });
});
