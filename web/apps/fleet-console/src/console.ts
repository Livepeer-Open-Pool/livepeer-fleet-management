// The fleet console's shell: it finds fleet control, signs the operator in
// with an API token kept in the browser, and hands the session to the page.
// Page-level content, so light DOM: the document's stylesheet styles it.
import { child, command, define, html, nothing, type Command, type TemplateResult } from '@gyral/core';
import { get } from '@gyral/http';
import { makeLocalStorageDriver, type StorageOutput } from '@gyral/core/storage';
import { ServerList } from '@lfm/contracts';
import { z } from 'zod';
import { call, type Session } from './api.ts';
import type { PageOut } from './page.ts';
import { FleetServers } from './servers.ts';

/** /config.json, at the site's root: where fleet control is. */
export const Config = z.object({ api: z.url() });

/** What the console keeps in the browser: the operator's token. */
const Kept = z.object({ token: z.string().min(1) });
export const session = makeLocalStorageDriver(Kept, { prefix: 'fleet-console:' });

export interface State {
  readonly api: string | undefined; // from /config.json
  readonly configError: string | undefined;
  /** Fleet control and the token it accepted, once both are known; handed to the page. */
  readonly session: Session | undefined;
  readonly token: string | undefined;
  readonly signIn: { readonly token: string; readonly busy: boolean; readonly error: string | undefined };
}

export type Msg =
  | { readonly _tag: 'ConfigLoaded'; readonly api: string }
  | { readonly _tag: 'ConfigFailed'; readonly reason: string }
  | { readonly _tag: 'Kept'; readonly result: StorageOutput<z.infer<typeof Kept>> }
  | { readonly _tag: 'TokenEdited'; readonly value: string }
  | { readonly _tag: 'SignIn' }
  | { readonly _tag: 'SignedIn'; readonly token: string }
  | { readonly _tag: 'SignInFailed'; readonly reason: string }
  | { readonly _tag: 'SignOut' }
  | { readonly _tag: 'PageSaid'; readonly out: PageOut };

/** The state with this token, and the session it makes once fleet control is known. */
const withToken = (s: State, token: string | undefined): State => ({
  ...s,
  token,
  session: s.api !== undefined && token !== undefined ? { api: s.api, token } : undefined,
});

const forget: Command<Msg> = command(session, { _tag: 'Remove', key: 'session' }, { key: 'session-write' });

export const FleetConsole = define<State, Msg>()('fleet-console', {
  shadow: false,
  init: () => [
    { api: undefined, configError: undefined, session: undefined, token: undefined, signIn: { token: '', busy: false, error: undefined } },
    [
      get('/config.json', {
        schema: Config,
        onSuccess: (c): Msg => ({ _tag: 'ConfigLoaded', api: c.api }),
        onFailure: (): Msg => ({ _tag: 'ConfigFailed', reason: 'The console has no /config.json naming fleet control.' }),
        key: 'config',
      }),
    ],
  ],
  // The kept token, now and whenever another tab signs in or out.
  subscriptions: () => [
    command(session, { _tag: 'Watch', key: 'session' }, {
      key: 'session-watch',
      onSuccess: (result): Msg => ({ _tag: 'Kept', result }),
    }),
  ],
  intent: {
    TokenEdited: ({ value }) => ({ _tag: 'TokenEdited', value: value ?? '' }),
    SignIn: true,
    SignOut: true,
    PageSaid: child(FleetServers, (out) => ({ _tag: 'PageSaid', out })),
  },
  update: {
    ConfigLoaded: (s, m) => withToken({ ...s, api: m.api, configError: undefined }, s.token),
    ConfigFailed: (s, m) => ({ ...s, configError: m.reason }),
    Kept: (s, m) => {
      if (m.result._tag !== 'StorageChanged' && m.result._tag !== 'StorageValue') {
        return s;
      }
      const token = m.result.entry.found ? m.result.entry.value.token : undefined;
      return token === s.token ? s : withToken(s, token);
    },
    TokenEdited: (s, m) => ({ ...s, signIn: { ...s.signIn, token: m.value, error: undefined } }),
    SignIn: (s) => {
      const token = s.signIn.token.trim();
      if (s.api === undefined || token === '' || s.signIn.busy) {
        return s;
      }
      // Fleet control accepts the token when it answers with the servers.
      return [
        { ...s, signIn: { ...s.signIn, busy: true, error: undefined } },
        [
          call<ServerList, Msg>({ api: s.api, token }, 'GET', '/v1/servers', {
            schema: ServerList,
            onSuccess: () => ({ _tag: 'SignedIn', token }),
            onFailure: (reason) => ({ _tag: 'SignInFailed', reason }),
            key: 'sign-in',
          }),
        ],
      ];
    },
    SignedIn: (s, m) => [
      withToken({ ...s, signIn: { token: '', busy: false, error: undefined } }, m.token),
      [command(session, { _tag: 'Write', key: 'session', value: { token: m.token } }, { key: 'session-write' })],
    ],
    SignInFailed: (s, m) => ({ ...s, signIn: { ...s.signIn, busy: false, error: m.reason } }),
    SignOut: (s) => [withToken(s, undefined), [forget]],
    // A page found fleet control no longer knows the token.
    PageSaid: (s) => [withToken(s, undefined), [forget]],
  },
  view: (s, i) => html`
    <header>
      <h1>Fleet console</h1>
      ${s.session === undefined ? nothing : html`<button type="button" data-intent=${i.SignOut}>Sign out</button>`}
    </header>
    <main>${body(s, i.PageSaid, i.SignIn, i.TokenEdited)}</main>
  `,
});

function body(s: State, pageSaid: string, signIn: string, tokenEdited: string): TemplateResult {
  if (s.configError !== undefined) {
    return html`<p role="alert">${s.configError}</p>`;
  }
  if (s.api === undefined) {
    return html`<p role="status">Finding fleet control…</p>`;
  }
  if (s.session === undefined) {
    return html`
      <section aria-labelledby="sign-in">
        <h2 id="sign-in">Sign in</h2>
        <p>Use the operator's API token. The console keeps it in this browser until you sign out.</p>
        <form data-intent=${signIn}>
          <label>
            API token
            <input type="password" name="token" autocomplete="off" required
              value=${s.signIn.token} data-intent=${tokenEdited} />
          </label>
          <button type="submit" aria-busy=${s.signIn.busy} ?disabled=${s.signIn.busy}>Sign in</button>
        </form>
        ${s.signIn.error === undefined ? nothing : html`<p role="alert">${s.signIn.error}</p>`}
      </section>
    `;
  }
  return html`<fleet-servers .session=${s.session} data-intent=${pageSaid}></fleet-servers>`;
}
