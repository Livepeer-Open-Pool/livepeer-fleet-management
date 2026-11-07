import { http } from '@gyral/http';
import { initial, inputsFor, step } from '@gyral/testing';
import { describe, expect, it } from 'vitest';
import { PoolSignIn, type Msg, type State } from './sign-in.ts';
import { wallet } from './wallet.ts';

const spec = PoolSignIn.spec;
const props = {
  regions: [
    { id: 'us-east', name: 'US East', api: 'https://us-east.pool.example' },
    { id: 'eu-west', name: 'EU West', api: 'https://eu-west.pool.example' },
  ],
};
const run = (s: State, m: Msg) => step(spec, s, m, props);
const requests = (commands: Parameters<typeof inputsFor>[0]) => inputsFor(commands, http);
const start = (): State => initial(spec, props).state;

describe('signing in with a wallet', () => {
  it('asks the first region for a nonce, then has the wallet sign a message naming it', () => {
    const asked = run(start(), { _tag: 'SignIn' });
    expect(requests(asked.commands)).toEqual([expect.objectContaining({ url: 'https://us-east.pool.example/v1/sign-in/wallet/nonce', method: 'POST' })]);
    const got = run(asked.state, { _tag: 'Nonce', via: 0, nonce: { nonce: 'n1', chain_id: 42161 } });
    expect(inputsFor(got.commands, wallet)).toEqual([{ _tag: 'SignIn', chainId: 42161, nonce: 'n1' }]);
  });

  it('asks the next region when one does not answer, and signs in where the nonce came from', () => {
    let s = run(start(), { _tag: 'SignIn' }).state;
    const next = run(s, { _tag: 'NonceFailed', via: 0, reason: 'US East did not answer.', status: 0 });
    expect(requests(next.commands)).toEqual([expect.objectContaining({ url: 'https://eu-west.pool.example/v1/sign-in/wallet/nonce' })]);
    s = run(next.state, { _tag: 'Nonce', via: 1, nonce: { nonce: 'n2', chain_id: 42161 } }).state;
    const signed = run(s, { _tag: 'Signed', signed: { address: '0xabc', message: 'the message', signature: '0xsig' } });
    expect(requests(signed.commands)).toEqual([
      expect.objectContaining({ url: 'https://eu-west.pool.example/v1/sign-in/wallet', body: { message: 'the message', signature: '0xsig' } }),
    ]);
  });

  it('says why the wallet did not sign', () => {
    const s = run(run(start(), { _tag: 'SignIn' }).state, { _tag: 'Nonce', via: 0, nonce: { nonce: 'n1', chain_id: 42161 } }).state;
    expect(run(s, { _tag: 'WalletFailed', error: { _tag: 'NoWallet' } }).state).toMatchObject({
      busy: false, error: 'No Ethereum wallet was found in this browser. Install one, such as MetaMask, and reload this page.',
    });
    expect(run(s, { _tag: 'WalletFailed', error: { _tag: 'Refused' } }).state.error).toBe('Your wallet did not sign. Signing sends no transaction and costs nothing.');
  });

  it('says so when no region answers', () => {
    let s = run(start(), { _tag: 'SignIn' }).state;
    s = run(s, { _tag: 'NonceFailed', via: 0, reason: 'US East did not answer.', status: 0 }).state;
    const last = run(s, { _tag: 'NonceFailed', via: 1, reason: 'EU West did not answer.', status: 0 });
    expect(last.commands).toEqual([]);
    expect(last.state.error).toBe('No region answered. Try again in a moment.');
  });
});
