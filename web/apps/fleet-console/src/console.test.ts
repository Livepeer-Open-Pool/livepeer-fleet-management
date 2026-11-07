import { http } from '@gyral/http';
import { router } from '@gyral/router';
import { initial, inputsFor, step } from '@gyral/testing';
import { describe, expect, it } from 'vitest';
import { FleetConsole, session, type State } from './console.ts';

const spec = FleetConsole.spec;
const api = 'https://fleet.example.com';
const requests = (commands: Parameters<typeof inputsFor>[0]) => inputsFor(commands, http);
const configured = (): State => step(spec, initial(spec).state, { _tag: 'ConfigLoaded', api }).state;

describe('signing in', () => {
  it('first finds fleet control in /config.json', () => {
    expect(requests(initial(spec).commands)).toEqual([expect.objectContaining({ url: '/config.json' })]);
  });

  it('asks fleet control whether it knows the token, and keeps the token when it does', () => {
    const s = step(spec, configured(), { _tag: 'TokenEdited', value: ' tok ' }).state;
    const asked = step(spec, s, { _tag: 'SignIn' });
    expect(asked.state.signIn.busy).toBe(true);
    expect(requests(asked.commands)).toEqual([
      expect.objectContaining({ url: `${api}/v1/servers`, method: 'GET', headers: { Authorization: 'Bearer tok' } }),
    ]);
    const done = step(spec, asked.state, { _tag: 'SignedIn', token: 'tok' });
    expect(done.state.session).toEqual({ api, token: 'tok' });
    expect(inputsFor(done.commands, session)).toEqual([{ _tag: 'Write', key: 'session', value: { token: 'tok' } }]);
  });

  it('says why fleet control refused the token, and keeps nothing', () => {
    let s = step(spec, configured(), { _tag: 'TokenEdited', value: 'wrong' }).state;
    s = step(spec, s, { _tag: 'SignIn' }).state;
    const refused = step(spec, s, { _tag: 'SignInFailed', reason: 'Fleet control does not know this token.' });
    expect(refused.state.session).toBeUndefined();
    expect(refused.state.signIn).toEqual({ token: 'wrong', busy: false, error: 'Fleet control does not know this token.' });
    expect(refused.commands).toEqual([]);
  });

  it('uses a token kept from before, once it knows where fleet control is', () => {
    const kept = step(spec, initial(spec).state, {
      _tag: 'Kept', result: { _tag: 'StorageValue', key: 'session', entry: { found: true, value: { token: 'tok' } } },
    } as never);
    expect(kept.state.session).toBeUndefined();
    expect(step(spec, kept.state, { _tag: 'ConfigLoaded', api }).state.session).toEqual({ api, token: 'tok' });
  });
});

describe('signing out', () => {
  const signedIn = (): State => step(spec, configured(), { _tag: 'SignedIn', token: 'tok' }).state;

  it('forgets the token when the operator signs out', () => {
    const out = step(spec, signedIn(), { _tag: 'SignOut' });
    expect(out.state.session).toBeUndefined();
    expect(inputsFor(out.commands, session)).toEqual([{ _tag: 'Remove', key: 'session' }]);
  });

  it('forgets it when a page finds fleet control no longer knows it', () => {
    const out = step(spec, signedIn(), { _tag: 'PageSaid', out: { _tag: 'Unauthorized' } });
    expect(out.state.session).toBeUndefined();
    expect(inputsFor(out.commands, session)).toEqual([{ _tag: 'Remove', key: 'session' }]);
  });
});

describe('pages', () => {
  const at = (pathname: string, seq = 1) => ({
    _tag: 'Routed' as const,
    location: { href: `http://console.example.com${pathname}`, pathname, search: '', hash: '', seq },
  });

  it('shows the page its address names, titled after it', () => {
    const servers = step(spec, configured(), at('/', 0));
    expect(servers.state.route?.name).toBe('servers');
    expect(inputsFor(servers.commands, router)).toEqual([
      expect.objectContaining({ _tag: 'Head', head: expect.objectContaining({ title: 'Servers · Fleet console' }) }),
    ]);
    const deployments = step(spec, configured(), at('/deployments'));
    expect(deployments.state.route?.name).toBe('deployments');
    expect(inputsFor(deployments.commands, router)).toEqual([
      expect.objectContaining({ _tag: 'Head', head: expect.objectContaining({ title: 'Deployments · Fleet console' }) }),
    ]);
  });

  it('shows usage at /usage', () => {
    const usage = step(spec, configured(), at('/usage'));
    expect(usage.state.route?.name).toBe('usage');
    expect(inputsFor(usage.commands, router)).toEqual([
      expect.objectContaining({ head: expect.objectContaining({ title: 'Usage · Fleet console' }) }),
    ]);
  });

  it('names no page at an address it does not know', () => {
    const lost = step(spec, configured(), at('/nowhere'));
    expect(lost.state.route).toBeUndefined();
    expect(inputsFor(lost.commands, router)).toEqual([
      expect.objectContaining({ head: expect.objectContaining({ title: 'No such page · Fleet console' }) }),
    ]);
  });
});
