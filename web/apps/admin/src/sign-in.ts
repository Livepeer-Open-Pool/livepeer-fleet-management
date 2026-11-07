// Signing the operator in: a code is mailed to their address, and the code
// is exchanged for a session. The first region that answers mails the code,
// and the code is good only there, so the site signs in through that
// region. Every region shares the session secret, so the session works in
// all of them (docs/SECURITY.md).
import { define, html, nothing, outputs, prop, type Command } from '@gyral/core';
import { Session } from '@lfm/contracts';
import { z } from 'zod';
import { Region, call, type Region as RegionT } from '@lfm/regions';

export type SignInOut = { readonly _tag: 'SignedIn'; readonly session: Session };
const emit = outputs<SignInOut>();

export interface State {
  readonly email: string;
  readonly code: string;
  /** The region that mailed the code, by its place in the list; undefined before one has. */
  readonly via: number | undefined;
  readonly busy: boolean;
  readonly sent: string | undefined; // what the site says once a code is on its way
  readonly error: string | undefined;
}

export type Msg =
  | { readonly _tag: 'EmailEdited'; readonly value: string }
  | { readonly _tag: 'CodeEdited'; readonly value: string }
  | { readonly _tag: 'AskCode' }
  | { readonly _tag: 'CodeSent'; readonly via: number }
  | { readonly _tag: 'CodeFailed'; readonly via: number; readonly reason: string; readonly status: number }
  | { readonly _tag: 'SignIn' }
  | { readonly _tag: 'SignedIn'; readonly session: Session }
  | { readonly _tag: 'SignInFailed'; readonly reason: string; readonly status: number }
  | { readonly _tag: 'AskAgain' };

/** Asks the region at place `via` to mail a code. */
const askCode = (regions: readonly RegionT[], via: number, email: string): Command<Msg> =>
  call<unknown, Msg>(regions[via]!, undefined, 'POST', '/v1/sign-in/operator/code', {
    body: { email },
    onSuccess: () => ({ _tag: 'CodeSent', via }),
    onFailure: (reason, status) => ({ _tag: 'CodeFailed', via, reason, status }),
    key: 'sign-in',
  });

/** A region that did not answer, or answered with its own failure: the next one may. */
const unreachable = (status: number): boolean => status === 0 || status >= 500;

const props = { regions: prop.value(z.array(Region).readonly(), { required: true }) };

export const PoolSignIn = define<State, Msg, { readonly regions: readonly RegionT[] }, SignInOut>()('pool-sign-in', {
  shadow: false,
  props,
  init: () => ({ email: '', code: '', via: undefined, busy: false, sent: undefined, error: undefined }),
  intent: {
    EmailEdited: ({ value }) => ({ _tag: 'EmailEdited', value: value ?? '' }),
    CodeEdited: ({ value }) => ({ _tag: 'CodeEdited', value: value ?? '' }),
    AskCode: true,
    SignIn: true,
    AskAgain: true,
  },
  update: {
    EmailEdited: (s, m) => ({ ...s, email: m.value, error: undefined }),
    CodeEdited: (s, m) => ({ ...s, code: m.value, error: undefined }),
    AskCode: (s, _m, { props: p }) => {
      const email = s.email.trim();
      if (s.busy || email === '') {
        return s;
      }
      return [{ ...s, busy: true, error: undefined, sent: undefined }, [askCode(p.regions, 0, email)]];
    },
    CodeSent: (s, m) => ({
      ...s,
      busy: false,
      via: m.via,
      code: '',
      sent: 'If that is the operator’s address, a code is on its way. It works for ten minutes.',
    }),
    CodeFailed: (s, m, { props: p }) => {
      if (unreachable(m.status) && m.via + 1 < p.regions.length) {
        return [s, [askCode(p.regions, m.via + 1, s.email.trim())]];
      }
      return { ...s, busy: false, error: unreachable(m.status) ? 'No region answered. Try again in a moment.' : m.reason };
    },
    SignIn: (s, _m, { props: p }) => {
      const code = s.code.trim();
      if (s.busy || s.via === undefined || code === '') {
        return s;
      }
      return [
        { ...s, busy: true, error: undefined },
        [
          call<Session, Msg>(p.regions[s.via]!, undefined, 'POST', '/v1/sign-in/operator', {
            body: { email: s.email.trim(), code },
            schema: Session,
            onSuccess: (session) => ({ _tag: 'SignedIn', session }),
            onFailure: (reason, status) => ({ _tag: 'SignInFailed', reason, status }),
            key: 'sign-in',
          }),
        ],
      ];
    },
    SignedIn: (s, m) => [{ ...s, busy: false, code: '' }, [emit({ _tag: 'SignedIn', session: m.session })]],
    SignInFailed: (s, m, { props: p }) => {
      if (m.status === 401) {
        return { ...s, busy: false, error: 'That code was not accepted. Check it, or ask for another.' };
      }
      // The region that mailed the code is gone, and its code with it.
      const region = s.via === undefined ? 'The region' : p.regions[s.via]!.name;
      return unreachable(m.status)
        ? { ...s, busy: false, via: undefined, sent: undefined, error: `${region} did not answer. Ask for another code.` }
        : { ...s, busy: false, error: m.reason };
    },
    AskAgain: (s) => ({ ...s, via: undefined, code: '', sent: undefined, error: undefined }),
  },
  view: (s, i) => html`
    <section aria-labelledby="sign-in" class="sign-in">
      <h1 id="sign-in">Operator sign-in</h1>
      ${s.via === undefined
        ? html`
            <p>The pool mails a sign-in code to the operator’s address.</p>
            <form data-intent=${i.AskCode}>
              <label>
                Email
                <input type="email" name="email" autocomplete="email" required value=${s.email} data-intent=${i.EmailEdited} />
              </label>
              <button type="submit" aria-busy=${s.busy} ?disabled=${s.busy}>Email me a code</button>
            </form>
          `
        : html`
            <p role="status">${s.sent}</p>
            <form data-intent=${i.SignIn}>
              <label>
                Code
                <input name="code" inputmode="numeric" autocomplete="one-time-code" pattern="[0-9]{6}" required
                  value=${s.code} data-intent=${i.CodeEdited} />
              </label>
              <button type="submit" aria-busy=${s.busy} ?disabled=${s.busy}>Sign in</button>
              <button type="button" data-intent=${i.AskAgain}>Ask for another code</button>
            </form>
          `}
      ${s.error === undefined ? nothing : html`<p role="alert">${s.error}</p>`}
    </section>
  `,
});
