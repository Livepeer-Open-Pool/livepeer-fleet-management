// Signing a member in with their wallet. The first region that answers
// gives a nonce, the wallet signs a sign-in message naming it, and that
// region exchanges the signature for a session. Every region shares the
// session secret, so the session works in all of them (docs/SECURITY.md).
import { define, html, nothing, outputs, prop, type Command } from '@gyral/core';
import { Session, WalletNonce } from '@lfm/contracts';
import { Region, call, type Region as RegionT } from '@lfm/regions';
import { z } from 'zod';
import { walletCommand, walletReason, type Signed, type WalletError } from './wallet.ts';

export type SignInOut = { readonly _tag: 'SignedIn'; readonly session: Session };
const emit = outputs<SignInOut>();

export interface State {
  readonly busy: boolean;
  readonly via: number | undefined; // the region that gave the nonce, by its place in the list
  readonly error: string | undefined;
}

export type Msg =
  | { readonly _tag: 'SignIn' }
  | { readonly _tag: 'Nonce'; readonly via: number; readonly nonce: WalletNonce }
  | { readonly _tag: 'NonceFailed'; readonly via: number; readonly reason: string; readonly status: number }
  | { readonly _tag: 'Signed'; readonly signed: Signed }
  | { readonly _tag: 'WalletFailed'; readonly error: WalletError }
  | { readonly _tag: 'SignedIn'; readonly session: Session }
  | { readonly _tag: 'SignInFailed'; readonly reason: string; readonly status: number };

const askNonce = (regions: readonly RegionT[], via: number): Command<Msg> =>
  call(regions[via]!, undefined, 'POST', '/v1/sign-in/wallet/nonce', {
    schema: WalletNonce,
    onSuccess: (nonce): Msg => ({ _tag: 'Nonce', via, nonce }),
    onFailure: (reason, status): Msg => ({ _tag: 'NonceFailed', via, reason, status }),
    key: 'sign-in',
  });

/** A region that did not answer, or answered with its own failure: the next one may. */
const unreachable = (status: number): boolean => status === 0 || status >= 500;

export const PoolSignIn = define<State, Msg, { readonly regions: readonly RegionT[] }, SignInOut>()('member-sign-in', {
  shadow: false,
  props: { regions: prop.value(z.array(Region).readonly(), { required: true }) },
  init: () => ({ busy: false, via: undefined, error: undefined }),
  intent: { SignIn: true },
  update: {
    SignIn: (s, _m, { props: p }) => (s.busy ? s : [{ busy: true, via: undefined, error: undefined }, [askNonce(p.regions, 0)]]),
    Nonce: (s, m) => [
      { ...s, via: m.via },
      [walletCommand<Msg>({ _tag: 'SignIn', chainId: m.nonce.chain_id, nonce: m.nonce.nonce }, (signed) => ({ _tag: 'Signed', signed }), (error) => ({ _tag: 'WalletFailed', error }))],
    ],
    NonceFailed: (s, m, { props: p }) => {
      if (unreachable(m.status) && m.via + 1 < p.regions.length) {
        return [s, [askNonce(p.regions, m.via + 1)]];
      }
      return { ...s, busy: false, error: unreachable(m.status) ? 'No region answered. Try again in a moment.' : m.reason };
    },
    Signed: (s, m, { props: p }) =>
      s.via === undefined
        ? s
        : [
            s,
            [
              call(p.regions[s.via]!, undefined, 'POST', '/v1/sign-in/wallet', {
                body: { message: m.signed.message, signature: m.signed.signature },
                schema: Session,
                onSuccess: (session): Msg => ({ _tag: 'SignedIn', session }),
                onFailure: (reason, status): Msg => ({ _tag: 'SignInFailed', reason, status }),
                key: 'sign-in',
              }),
            ],
          ],
    WalletFailed: (s, m) => ({ ...s, busy: false, error: walletReason(m.error) }),
    SignedIn: (s, m) => [{ ...s, busy: false }, [emit({ _tag: 'SignedIn', session: m.session })]],
    SignInFailed: (s, m) => ({
      ...s,
      busy: false,
      error: m.status === 401 ? 'The pool did not accept the signature. Check your computer’s clock, and try again.' : m.reason,
    }),
  },
  view: (s, i) => html`
    <section aria-labelledby="sign-in" class="sign-in">
      <h1 id="sign-in">Sign in with your wallet</h1>
      <p>Open Pool knows its members by their wallet: the address you sign in with is where you are paid.</p>
      <ol>
        <li>Your wallet asks to share your address with this site.</li>
        <li>It then asks you to sign a message. Signing sends no transaction and costs nothing.</li>
      </ol>
      <p><button type="button" data-intent=${i.SignIn} aria-busy=${s.busy} ?disabled=${s.busy}>Sign in with your wallet</button></p>
      ${s.error === undefined ? nothing : html`<p role="alert">${s.error}</p>`}
    </section>
  `,
});
