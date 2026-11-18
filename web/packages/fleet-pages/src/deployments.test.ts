import { http } from '@gyral/http';
import { initial, inputsFor, outputsIn, step, subscriptionsFor } from '@gyral/testing';
import type { Deployment, DeploymentTest, Rollout } from '@lfm/contracts';
import { describe, expect, it } from 'vitest';
import { FleetDeployments, fromForm, toForm, type State } from './deployments.ts';

const spec = FleetDeployments.spec;
const api = 'https://fleet.example.com';
const props = { session: { api, token: 'tok' } };
const requests = (commands: Parameters<typeof inputsFor>[0]) => inputsFor(commands, http);

const chat: Deployment = {
  id: 'chat', capability: 'llm', image: `registry.example.com/chat@sha256:${'a'.repeat(64)}`,
  command: ['--model', 'small'], env: [{ name: 'LOG', value: 'debug' }, { name: 'EMPTY', value: '' }],
  port: 8000, gpus: 'all', shm_size: '8g', cache_path: '/models', mode: 'single-shot', capacity: 4,
  price_usd: '0.002', price_unit: 'request', events_path: '', envelope: '',
};

const test: DeploymentTest = {
  method: 'POST', path: '/v1/chat', headers: [], body_kind: 'json', body: '{"prompt":"hi"}', parts: [], expect_status: 200,
  expect_content_type: 'application/json', expect_contains: [], expect_json: [], expect_min_bytes: 0,
  expect_stream: { min_events: 0, last_contains: '' }, timeout_ms: 30000,
};

const listed = (): State => step(spec, initial(spec, props).state, { _tag: 'Listed', deployments: [chat] }, props).state;
const editing = (): State => step(spec, listed(), { _tag: 'Edit', id: 'chat' }, props).state;

describe('the list', () => {
  it('lists the deployments with the session it was given', () => {
    expect(requests(initial(spec, props).commands)[0]).toEqual(
      expect.objectContaining({ url: `${api}/v1/deployments`, method: 'GET', headers: { Authorization: 'Bearer tok' } }),
    );
  });

  it('tells the shell when fleet control no longer knows the token', () => {
    const out = step(spec, listed(), { _tag: 'ListFailed', reason: 'Fleet control does not know this token.', status: 401 }, props);
    expect(outputsIn(out.commands, FleetDeployments)).toEqual([{ _tag: 'Unauthorized' }]);
  });
});

describe('rollouts', () => {
  const moving: Rollout = {
    deployment_id: 'chat',
    instances: [{ server_id: 'gpu-1', state: 'draining', rotation: 'out', sessions: 1, moving_ms: 1000 }],
  };
  const settled: Rollout = { deployment_id: 'chat', instances: [{ server_id: 'gpu-1', state: 'done', rotation: 'in', sessions: 0, moving_ms: 0 }] };

  it('are asked for with the deployments', () => {
    expect(requests(initial(spec, props).commands).map((r) => r.url)).toEqual([`${api}/v1/deployments`, `${api}/v1/rollouts`]);
    expect(requests(step(spec, listed(), { _tag: 'Refresh' }, props).commands).map((r) => r.url)).toEqual([
      `${api}/v1/deployments`, `${api}/v1/rollouts`,
    ]);
  });

  it('are asked for again every few seconds while one is under way, and no longer once all have settled', () => {
    const watching = step(spec, listed(), { _tag: 'RolloutsListed', rollouts: [moving] }, props).state;
    expect(subscriptionsFor(spec, watching, props)).toHaveLength(1);
    expect(requests(step(spec, watching, { _tag: 'Watch' }, props).commands).map((r) => r.url)).toEqual([`${api}/v1/rollouts`]);
    const done = step(spec, watching, { _tag: 'RolloutsListed', rollouts: [settled] }, props).state;
    expect(done.rollouts).toEqual([settled]);
    expect(subscriptionsFor(spec, done, props)).toEqual([]);
    expect(subscriptionsFor(spec, listed(), props)).toEqual([]);
  });

  it('leave the deployments shown when fleet control gives none, and say why', () => {
    const failed = step(spec, listed(), { _tag: 'RolloutsFailed', reason: 'Fleet control could not be reached.', status: 0 }, props);
    expect(failed.state.deployments).toEqual([chat]);
    expect(failed.state.rolloutError).toBe('Fleet control could not be reached.');
    expect(step(spec, failed.state, { _tag: 'RolloutsListed', rollouts: [settled] }, props).state.rolloutError).toBeUndefined();
    const signedOut = step(spec, listed(), { _tag: 'RolloutsFailed', reason: 'Fleet control does not know this token.', status: 401 }, props);
    expect(outputsIn(signedOut.commands, FleetDeployments)).toEqual([{ _tag: 'Unauthorized' }]);
  });
});

describe("a deployment's form", () => {
  it('shows a deployment as it is, and gives it back unchanged', () => {
    const { form, fixed } = toForm(chat);
    expect(form.command).toBe('--model\nsmall');
    expect(form.env).toBe('LOG=debug\nEMPTY=');
    expect(form.price_usd).toBe('0.002');
    expect(fromForm(form, fixed)).toEqual(chat);
  });

  it("keeps a deployment's envelope as it was written, and trims only around it", () => {
    const envelope = '{"runner_contract":1,"endpoints":{"chat_completions":{"profile":"openai.chat.v1"}}}';
    const { form, fixed } = toForm({ ...chat, envelope });
    expect(form.envelope).toBe(envelope);
    expect(fromForm({ ...form, envelope: `  ${envelope}\n` }, fixed).envelope).toBe(envelope);
  });

  it('prices by the request for single requests, and by the hour for sessions', () => {
    const { form, fixed } = toForm(chat);
    expect(fromForm({ ...form, mode: 'persistent' }, fixed)).toEqual(
      expect.objectContaining({ mode: 'persistent', price_unit: 'hour' }),
    );
  });

  it('reads one argument and one variable a line, skipping blank lines', () => {
    const { form, fixed } = toForm(chat);
    const read = fromForm({ ...form, command: '\n--model\r\n\nlarge\n', env: 'A=1=2\n\nB=\n' }, fixed);
    expect(read.command).toEqual(['--model', 'large']);
    expect(read.env).toEqual([{ name: 'A', value: '1=2' }, { name: 'B', value: '' }]);
  });

  it('keeps as they are the arguments and variables a line cannot show', () => {
    const pem = { ...chat, command: ['--prompt', ''], env: [{ name: 'CERT', value: 'line one\nline two==' }] };
    const { form, fixed } = toForm(pem);
    expect(fixed).toEqual({ command: ['--prompt', ''], env: [{ name: 'CERT', value: 'line one\nline two==' }] });
    expect(fromForm({ ...form, command: 'ignored', env: 'IGNORED=1' }, fixed)).toEqual(pem);
  });
});

describe('saving a deployment', () => {
  it('opens an empty form for a new deployment, and puts it under the id typed', () => {
    let s = step(spec, listed(), { _tag: 'New' }, props).state;
    expect(s.editing?.id).toBeUndefined();
    expect(s.editing?.test).toBeUndefined();
    s = step(spec, s, { _tag: 'Edited', field: 'id', value: 'live' }, props).state;
    const saving = step(spec, s, { _tag: 'Save' }, props);
    expect(requests(saving.commands)).toEqual([
      expect.objectContaining({ url: `${api}/v1/deployments/live`, method: 'PUT', body: expect.objectContaining({ id: 'live' }) }),
    ]);
    expect(saving.state.editing?.busy).toBe(true);
  });

  it('changes a price, then closes the form and lists the deployments again', () => {
    const s = step(spec, editing(), { _tag: 'Edited', field: 'price_usd', value: '0.003' }, props).state;
    const saving = step(spec, s, { _tag: 'Save' }, props);
    expect(requests(saving.commands)).toEqual([
      expect.objectContaining({ url: `${api}/v1/deployments/chat`, method: 'PUT', body: { ...chat, price_usd: '0.003' } }),
    ]);
    const saved = step(spec, saving.state, { _tag: 'Saved', deployment: { ...chat, price_usd: '0.003' } }, props);
    expect(saved.state.editing).toBeUndefined();
    expect(saved.state.notice).toBe('Saved chat.');
    expect(requests(saved.commands).map((r) => r.url)).toEqual([`${api}/v1/deployments`, `${api}/v1/rollouts`]);
  });

  it('keeps the form as typed when fleet control refuses it, saying why', () => {
    let s = step(spec, editing(), { _tag: 'Edited', field: 'price_usd', value: '-1' }, props).state;
    s = step(spec, s, { _tag: 'Save' }, props).state;
    const refused = step(spec, s, { _tag: 'SaveFailed', id: 'chat', reason: 'price_usd: does not match pattern', status: 400 }, props);
    expect(refused.state.editing?.form.price_usd).toBe('-1');
    expect(refused.state.editing?.busy).toBe(false);
    expect(refused.state.editing?.error).toBe('price_usd: does not match pattern');
  });

  it('ignores an answer about a deployment no longer being edited', () => {
    const s = step(spec, step(spec, editing(), { _tag: 'Save' }, props).state, { _tag: 'New' }, props).state;
    expect(step(spec, s, { _tag: 'SaveFailed', id: 'chat', reason: 'no', status: 400 }, props).state).toEqual(s);
  });
});

describe('deleting a deployment', () => {
  it('asks first, then deletes it', () => {
    expect(step(spec, editing(), { _tag: 'Delete' }, props).commands).toEqual([]);
    const asked = step(spec, editing(), { _tag: 'AskDelete' }, props);
    expect(asked.commands).toEqual([]);
    expect(asked.state.editing?.confirmDelete).toBe(true);
    expect(step(spec, asked.state, { _tag: 'KeepIt' }, props).state.editing?.confirmDelete).toBe(false);
    const deleting = step(spec, asked.state, { _tag: 'Delete' }, props);
    expect(requests(deleting.commands)).toEqual([expect.objectContaining({ url: `${api}/v1/deployments/chat`, method: 'DELETE' })]);
    const deleted = step(spec, deleting.state, { _tag: 'Deleted', id: 'chat' }, props);
    expect(deleted.state.editing).toBeUndefined();
    expect(deleted.state.notice).toBe('Deleted chat.');
  });

  it('says why fleet control would not delete it', () => {
    let s = step(spec, editing(), { _tag: 'AskDelete' }, props).state;
    s = step(spec, s, { _tag: 'Delete' }, props).state;
    const refused = step(spec, s, {
      _tag: 'DeleteFailed', id: 'chat', reason: 'servers are still assigned this deployment; assign them others first', status: 409,
    }, props);
    expect(refused.state.editing?.error).toBe('servers are still assigned this deployment; assign them others first');
    expect(refused.state.editing?.confirmDelete).toBe(false);
  });
});

describe("a deployment's test", () => {
  it('is loaded when the deployment is opened, as JSON to edit', () => {
    const opened = step(spec, listed(), { _tag: 'Edit', id: 'chat' }, props);
    expect(requests(opened.commands)).toEqual([expect.objectContaining({ url: `${api}/v1/deployments/chat/test`, method: 'GET' })]);
    const loaded = step(spec, opened.state, { _tag: 'TestLoaded', id: 'chat', test }, props).state;
    expect(loaded.editing?.test).toEqual(expect.objectContaining({ exists: true, text: JSON.stringify(test, null, 2) }));
  });

  it('starts from an example when the deployment has none', () => {
    const s = step(spec, editing(), { _tag: 'TestFailed', id: 'chat', reason: 'this deployment has no test', status: 404 }, props).state;
    expect(s.editing?.test?.exists).toBe(false);
    expect(s.editing?.test?.error).toBeUndefined();
    expect(JSON.parse(s.editing?.test?.text ?? '')).toEqual(expect.objectContaining({ method: 'GET', expect_status: 200 }));
  });

  it('is saved as the JSON typed, and says so when it is not JSON', () => {
    let s = step(spec, editing(), { _tag: 'TestLoaded', id: 'chat', test }, props).state;
    s = step(spec, s, { _tag: 'TestEdited', value: '{ "method": ' }, props).state;
    const notJson = step(spec, s, { _tag: 'SaveTest' }, props);
    expect(notJson.commands).toEqual([]);
    expect(notJson.state.editing?.test?.error).toMatch(/^The test is not JSON/);

    s = step(spec, s, { _tag: 'TestEdited', value: JSON.stringify({ ...test, timeout_ms: 5000 }) }, props).state;
    const saving = step(spec, s, { _tag: 'SaveTest' }, props);
    expect(requests(saving.commands)).toEqual([
      expect.objectContaining({ url: `${api}/v1/deployments/chat/test`, method: 'PUT', body: { ...test, timeout_ms: 5000 } }),
    ]);
    const saved = step(spec, saving.state, { _tag: 'TestSaved', id: 'chat', test: { ...test, timeout_ms: 5000 } }, props).state;
    expect(saved.editing?.test).toEqual(expect.objectContaining({ exists: true, busy: false, error: undefined }));
    expect(saved.notice).toBe('Saved the test of chat.');
  });

  it('is removed on request', () => {
    const s = step(spec, editing(), { _tag: 'TestLoaded', id: 'chat', test }, props).state;
    const removing = step(spec, s, { _tag: 'RemoveTest' }, props);
    expect(requests(removing.commands)).toEqual([expect.objectContaining({ url: `${api}/v1/deployments/chat/test`, method: 'DELETE' })]);
    const removed = step(spec, removing.state, { _tag: 'TestRemoved', id: 'chat' }, props).state;
    expect(removed.editing?.test?.exists).toBe(false);
    expect(removed.notice).toBe('Removed the test of chat.');
  });

  it("shows fleet control's reason when it refuses a test", () => {
    let s = step(spec, editing(), { _tag: 'TestLoaded', id: 'chat', test }, props).state;
    s = step(spec, s, { _tag: 'SaveTest' }, props).state;
    const refused = step(spec, s, { _tag: 'TestFailed', id: 'chat', reason: 'the test does not hold: timeout_ms', status: 400 }, props);
    expect(refused.state.editing?.test).toEqual(expect.objectContaining({ busy: false, error: 'the test does not hold: timeout_ms' }));
  });
});
