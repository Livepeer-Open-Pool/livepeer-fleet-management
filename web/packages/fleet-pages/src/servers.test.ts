import { http } from '@gyral/http';
import { initial, inputsFor, outputsIn, step } from '@gyral/testing';
import type { Agent, Server, TestResult } from '@lfm/contracts';
import { describe, expect, it } from 'vitest';
import { agentLabel } from './servers-view.ts';
import { FleetServers, parseAction, type State } from './servers.ts';

const spec = FleetServers.spec;
const api = 'https://fleet.example.com';
const props = { session: { api, token: 'tok' } };
const requests = (commands: Parameters<typeof inputsFor>[0]) => inputsFor(commands, http);

const server = (id: string): Server => ({
  id, owner_id: 'operator', deployments: ['chat'], retiring: false, relay_id: 'relay-1', sessions: 0,
  created_at: '2026-11-07T10:00:00Z',
  instances: [{ deployment_id: 'chat', rotation: 'probation', hold: false, reason: '', failures: 0, passes: 0, moving: false, leaving: false, capacity: 0 }],
});

const listed = (): State => ({ ...initial(spec, props).state, servers: [server('gpu-1'), server('gpu-2')] });

describe('servers', () => {
  it('lists the servers with the session it was given', () => {
    expect(requests(initial(spec, props).commands)[0]).toEqual(
      expect.objectContaining({ url: `${api}/v1/servers`, method: 'GET', headers: { Authorization: 'Bearer tok' } }),
    );
  });

  it('tells the shell when fleet control no longer knows the token', () => {
    const out = step(spec, listed(), { _tag: 'ListFailed', reason: 'Fleet control does not know this token.', status: 401 }, props);
    expect(outputsIn(out.commands, FleetServers)).toEqual([{ _tag: 'Unauthorized' }]);
    const other = step(spec, listed(), { _tag: 'ListFailed', reason: 'Fleet control could not be reached.', status: 0 }, props);
    expect(outputsIn(other.commands, FleetServers)).toEqual([]);
    expect(other.state.listError).toBe('Fleet control could not be reached.');
  });

  it('adds a server and shows its credential once', () => {
    let s = listed();
    s = step(spec, s, { _tag: 'AddEdited', field: 'id', value: 'gpu-3' }, props).state;
    s = step(spec, s, { _tag: 'AddEdited', field: 'deployments', value: 'chat, live,' }, props).state;
    const adding = step(spec, s, { _tag: 'Add' }, props);
    expect(requests(adding.commands)).toEqual([
      expect.objectContaining({
        url: `${api}/v1/servers`, method: 'POST',
        body: { id: 'gpu-3', owner_id: 'operator', deployments: ['chat', 'live'] },
      }),
    ]);
    const added = step(spec, adding.state, { _tag: 'Added', issued: { server: server('gpu-3'), credential: 'a'.repeat(64), agent_command: '' } }, props);
    expect(added.state.issued?.credential).toBe('a'.repeat(64));
    expect(added.state.add).toEqual({ id: '', owner: 'operator', deployments: '', busy: false, error: undefined });
    expect(requests(added.commands).map((r) => r.url)).toEqual([`${api}/v1/servers`, `${api}/v1/agents`]);
    expect(step(spec, added.state, { _tag: 'Dismiss' }, props).state.issued).toBeUndefined();
  });

  it('keeps the form as typed when fleet control refuses it, saying why', () => {
    let s = step(spec, listed(), { _tag: 'AddEdited', field: 'id', value: 'gpu-1' }, props).state;
    s = step(spec, s, { _tag: 'Add' }, props).state;
    const refused = step(spec, s, { _tag: 'AddFailed', reason: 'a server already has this id', status: 409 }, props);
    expect(refused.state.add).toEqual({ id: 'gpu-1', owner: 'operator', deployments: '', busy: false, error: 'a server already has this id' });
  });

  it('acts on one row at a time, without blocking another row', () => {
    const hold = step(spec, listed(), { _tag: 'Act', action: { _tag: 'Hold', server: 'gpu-1', deployment: 'chat', rotation: 'in' } }, props);
    expect(requests(hold.commands)).toEqual([
      expect.objectContaining({ url: `${api}/v1/servers/gpu-1/instances/chat/hold`, method: 'PUT', body: { rotation: 'in', reason: '' } }),
    ]);
    expect(hold.state.busy).toEqual({ 'gpu-1': true });
    expect(step(spec, hold.state, { _tag: 'Act', action: { _tag: 'Retire', server: 'gpu-1' } }, props).commands).toEqual([]);
    const other = step(spec, hold.state, { _tag: 'Act', action: { _tag: 'Retire', server: 'gpu-2' } }, props);
    expect(requests(other.commands)).toEqual([expect.objectContaining({ url: `${api}/v1/servers/gpu-2/retire`, method: 'POST' })]);

    const failed = step(spec, other.state, { _tag: 'ActFailed', server: 'gpu-2', reason: 'no server has this id', status: 404 }, props);
    expect(failed.state.busy).toEqual({ 'gpu-1': true });
    expect(failed.state.rowError).toEqual({ 'gpu-2': 'no server has this id' });
    const done = step(spec, failed.state, { _tag: 'Acted', server: 'gpu-1', issued: undefined }, props);
    expect(done.state.busy).toEqual({});
    expect(requests(done.commands).map((r) => r.url)).toEqual([`${api}/v1/servers`, `${api}/v1/agents`]);
  });

  it('shows a replaced credential once', () => {
    const asked = step(spec, listed(), { _tag: 'Act', action: { _tag: 'NewCredential', server: 'gpu-1' } }, props);
    expect(requests(asked.commands)).toEqual([expect.objectContaining({ url: `${api}/v1/servers/gpu-1/credential`, method: 'POST' })]);
    const done = step(spec, asked.state, { _tag: 'Acted', server: 'gpu-1', issued: { server: server('gpu-1'), credential: 'b'.repeat(64), agent_command: '' } }, props);
    expect(done.state.issued?.credential).toBe('b'.repeat(64));
  });

  it('caps the sessions an instance takes', () => {
    const asked = step(spec, listed(), { _tag: 'Act', action: { _tag: 'Cap', server: 'gpu-1', deployment: 'chat', capacity: 4 } }, props);
    expect(requests(asked.commands)).toEqual([
      expect.objectContaining({ url: `${api}/v1/servers/gpu-1/instances/chat/capacity`, method: 'PUT', body: { capacity: 4 } }),
    ]);
  });

  it('changes what a server runs, replacing its deployments', () => {
    const asked = step(spec, listed(), { _tag: 'Act', action: { _tag: 'SetDeployments', server: 'gpu-1', deployments: ['image', 'live'] } }, props);
    expect(requests(asked.commands)).toEqual([
      expect.objectContaining({ url: `${api}/v1/servers/gpu-1/deployments`, method: 'PUT', body: { deployments: ['image', 'live'] } }),
    ]);
    expect(asked.state.busy).toEqual({ 'gpu-1': true });
  });
});

describe("each server's agent", () => {
  const v1 = 'registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.0';
  const v2 = 'registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.1';

  it('is asked for with the servers', () => {
    expect(requests(initial(spec, props).commands).map((r) => r.url)).toEqual([`${api}/v1/servers`, `${api}/v1/agents`]);
  });

  it('is kept by server, and the servers stay when fleet control gives none', () => {
    const got = step(spec, listed(), { _tag: 'AgentsListed', wanted: v2, agents: [{ server_id: 'gpu-1', image: v1, state: 'behind' }] }, props).state;
    expect(got.agents).toEqual({ wanted: v2, of: { 'gpu-1': { server_id: 'gpu-1', image: v1, state: 'behind' } } });
    const failed = step(spec, got, { _tag: 'AgentsFailed', reason: 'Fleet control could not be reached.', status: 0 }, props);
    expect(failed.state.servers).toHaveLength(2);
    expect(failed.state.agentsError).toBe('Fleet control could not be reached.');
    const signedOut = step(spec, got, { _tag: 'AgentsFailed', reason: 'Fleet control does not know this token.', status: 401 }, props);
    expect(outputsIn(signedOut.commands, FleetServers)).toEqual([{ _tag: 'Unauthorized' }]);
  });

  it('is worded by the image it runs and how far it is from the one wanted', () => {
    const at = (state: Agent['state'], image = v1): Agent => ({ server_id: 'gpu-1', image, state });
    expect(agentLabel(at('current', v2), v2)).toBe('v0.1.1');
    expect(agentLabel(at('behind'), v2)).toBe('v0.1.0, behind v0.1.1');
    expect(agentLabel(at('draining'), v2)).toBe('v0.1.0, finishing its sessions to move to v0.1.1');
    expect(agentLabel(at('upgrading'), v2)).toBe('v0.1.0, moving to v0.1.1');
    expect(agentLabel(at('unknown', ''), v2)).toBe('does not say');
    expect(agentLabel(at('not_connected', ''), v2)).toBe('not connected');
    // An image named by digest, or with no tag, is shown as it is named.
    expect(agentLabel(at('current', `registry.example.com/agent@sha256:${'a'.repeat(64)}`), '')).toBe('sha256:aaaaaaaaaaaa…');
    expect(agentLabel(at('current', 'agent'), '')).toBe('agent');
    expect(agentLabel(undefined, v2)).toBe('');
  });
});

describe("a server's tests", () => {
  const result = (id: string, ok: boolean): TestResult => ({
    id: id.repeat(32), server_id: 'gpu-1', deployment_id: 'chat', at: '2026-11-18T10:00:00Z', ok, latency_ms: 42,
    detail: ok ? '' : 'status 503, want 200',
  });

  it('asks for the latest results of the server whose tests are opened', () => {
    const opened = step(spec, listed(), { _tag: 'ShowTests', server: 'gpu-1' }, props);
    expect(requests(opened.commands)).toEqual([
      expect.objectContaining({ url: `${api}/v1/servers/gpu-1/test-results`, method: 'GET', headers: { Authorization: 'Bearer tok' } }),
    ]);
    expect(opened.state.tests).toEqual({ server: 'gpu-1', results: undefined, error: undefined });
    const shown = step(spec, opened.state, { _tag: 'TestsListed', server: 'gpu-1', results: [result('a', false), result('b', true)] }, props);
    expect(shown.state.tests?.results?.map((r) => r.ok)).toEqual([false, true]);
  });

  it('shows one server’s at a time, and drops an answer about another', () => {
    let s = step(spec, listed(), { _tag: 'ShowTests', server: 'gpu-1' }, props).state;
    s = step(spec, s, { _tag: 'ShowTests', server: 'gpu-2' }, props).state;
    expect(step(spec, s, { _tag: 'TestsListed', server: 'gpu-1', results: [result('a', true)] }, props).state).toEqual(s);
    expect(step(spec, s, { _tag: 'TestsFailed', server: 'gpu-1', reason: 'no', status: 500 }, props).state).toEqual(s);
    expect(step(spec, s, { _tag: 'HideTests' }, props).state.tests).toBeUndefined();
  });

  it('says why fleet control gave none, and tells the shell of a token it no longer knows', () => {
    const s = step(spec, listed(), { _tag: 'ShowTests', server: 'gpu-1' }, props).state;
    const failed = step(spec, s, { _tag: 'TestsFailed', server: 'gpu-1', reason: 'no server has this id', status: 404 }, props);
    expect(failed.state.tests).toEqual({ server: 'gpu-1', results: undefined, error: 'no server has this id' });
    expect(outputsIn(failed.commands, FleetServers)).toEqual([]);
    const signedOut = step(spec, s, { _tag: 'TestsFailed', server: 'gpu-1', reason: 'Fleet control does not know this token.', status: 401 }, props);
    expect(outputsIn(signedOut.commands, FleetServers)).toEqual([{ _tag: 'Unauthorized' }]);
  });

  it('are asked for again when the page is refreshed', () => {
    const s = step(spec, listed(), { _tag: 'ShowTests', server: 'gpu-1' }, props).state;
    expect(requests(step(spec, s, { _tag: 'Refresh' }, props).commands).map((r) => r.url)).toEqual([
      `${api}/v1/servers`, `${api}/v1/agents`, `${api}/v1/servers/gpu-1/test-results`,
    ]);
    expect(requests(step(spec, listed(), { _tag: 'Refresh' }, props).commands).map((r) => r.url)).toEqual([`${api}/v1/servers`, `${api}/v1/agents`]);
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
    expect(parseAction(form({ server: 'gpu-1', deployment: 'chat', action: 'capacity', capacity: '4' }))).toEqual({
      _tag: 'Cap', server: 'gpu-1', deployment: 'chat', capacity: 4,
    });
    expect(parseAction(form({ server: 'gpu-1', deployment: 'chat', action: 'capacity', capacity: '' }))).toEqual({
      _tag: 'Cap', server: 'gpu-1', deployment: 'chat', capacity: 0,
    });
    expect(parseAction(form({ server: 'gpu-1', deployment: 'chat', action: 'capacity', capacity: '2.5' }))).toBeUndefined();
    expect(parseAction(form({ server: 'gpu-1', deployment: '', action: 'deployments', deployments: ' image, live ,' }))).toEqual({
      _tag: 'SetDeployments', server: 'gpu-1', deployments: ['image', 'live'],
    });
    expect(parseAction(form({ server: 'gpu-1', deployment: '', action: 'deployments', deployments: ' ' }))).toEqual({
      _tag: 'SetDeployments', server: 'gpu-1', deployments: [],
    });
    expect(parseAction(form({ server: 'gpu-1', deployment: '', action: 'in' }))).toBeUndefined();
    expect(parseAction(form({ server: '', deployment: 'chat', action: 'in' }))).toBeUndefined();
    expect(parseAction(form({ server: 'gpu-1', deployment: 'chat', action: 'launch' }))).toBeUndefined();
  });
});
