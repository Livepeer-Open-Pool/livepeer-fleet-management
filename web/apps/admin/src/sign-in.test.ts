import { http } from '@gyral/http';
import { initial, inputsFor, step } from '@gyral/testing';
import { describe, expect, it } from 'vitest';
import { PoolSignIn, type Msg, type State } from './sign-in.ts';

const spec = PoolSignIn.spec;
const regions = [
  { id: 'us-east', name: 'US East', api: 'https://us-east.pool.example' },
  { id: 'eu-west', name: 'EU West', api: 'https://eu-west.pool.example' },
];
const props = { regions };
const requests = (commands: Parameters<typeof inputsFor>[0]) => inputsFor(commands, http);
const run = (s: State, m: Parameters<typeof step<State, Msg, typeof props>>[2]) => step(spec, s, m, props);
const withEmail = (): State => run(initial(spec, props).state, { _tag: 'EmailEdited', value: ' ops@open-pool.test ' }).state;

describe('asking for a code', () => {
  it('asks the first region to mail it', () => {
    const asked = run(withEmail(), { _tag: 'AskCode' });
    expect(asked.state.busy).toBe(true);
    expect(requests(asked.commands)).toEqual([
      expect.objectContaining({ url: 'https://us-east.pool.example/v1/sign-in/operator/code', method: 'POST', body: { email: 'ops@open-pool.test' } }),
    ]);
  });

  it('asks the next region when one does not answer, and signs in through the one that mailed the code', () => {
    let s = run(withEmail(), { _tag: 'AskCode' }).state;
    const next = run(s, { _tag: 'CodeFailed', via: 0, reason: 'US East did not answer.', status: 0 });
    expect(requests(next.commands)).toEqual([expect.objectContaining({ url: 'https://eu-west.pool.example/v1/sign-in/operator/code' })]);
    s = run(next.state, { _tag: 'CodeSent', via: 1 }).state;
    s = run(s, { _tag: 'CodeEdited', value: '123456' }).state;
    const signIn = run(s, { _tag: 'SignIn' });
    expect(requests(signIn.commands)).toEqual([
      expect.objectContaining({ url: 'https://eu-west.pool.example/v1/sign-in/operator', body: { email: 'ops@open-pool.test', code: '123456' } }),
    ]);
  });

  it('says so when no region answers', () => {
    let s = run(withEmail(), { _tag: 'AskCode' }).state;
    s = run(s, { _tag: 'CodeFailed', via: 0, reason: 'US East did not answer.', status: 0 }).state;
    const last = run(s, { _tag: 'CodeFailed', via: 1, reason: 'EU West did not answer.', status: 0 });
    expect(last.commands).toEqual([]);
    expect(last.state).toMatchObject({ busy: false, via: undefined, error: 'No region answered. Try again in a moment.' });
  });

  it('does not ask another region when one refuses the address', () => {
    const s = run(withEmail(), { _tag: 'AskCode' }).state;
    const refused = run(s, { _tag: 'CodeFailed', via: 0, reason: 'The body is not an email address.', status: 400 });
    expect(refused.commands).toEqual([]);
    expect(refused.state.error).toBe('The body is not an email address.');
  });
});

describe('signing in with the code', () => {
  const sent = (): State => {
    const s = run(run(withEmail(), { _tag: 'AskCode' }).state, { _tag: 'CodeSent', via: 0 }).state;
    return run(s, { _tag: 'CodeEdited', value: '000000' }).state;
  };

  it('says a wrong code was not accepted, and keeps the code to try again', () => {
    const s = run(sent(), { _tag: 'SignIn' }).state;
    const refused = run(s, { _tag: 'SignInFailed', reason: 'US East no longer accepts your session.', status: 401 });
    expect(refused.state).toMatchObject({ busy: false, via: 0, error: 'That code was not accepted. Check it, or ask for another.' });
  });

  it('asks for another code when the region that mailed it stops answering', () => {
    const s = run(sent(), { _tag: 'SignIn' }).state;
    const gone = run(s, { _tag: 'SignInFailed', reason: 'US East did not answer.', status: 0 });
    expect(gone.state).toMatchObject({ via: undefined, error: 'US East did not answer. Ask for another code.' });
  });
});
