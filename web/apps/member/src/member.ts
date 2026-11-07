// The member site's shell: it finds the regions in /config.json, signs the
// member in with their wallet, keeps the session in the browser, and hands
// every page the regions, the session's token and the member's address.
// Page-level content, so light DOM: the document's stylesheet styles it.
import { child, command, define, each, html, nothing, type Command, type TemplateResult } from '@gyral/core';
import { get } from '@gyral/http';
import { makeLocalStorageDriver, type StorageOutput } from '@gyral/core/storage';
import { listen, setHead, type RouteLocation } from '@gyral/router';
import { Session } from '@lfm/contracts';
import { Config, regionOf, type Region } from '@lfm/regions';
import { z } from 'zod';
import type { MemberCtx } from './ctx.ts';
import { pages, titleOf, type Route } from './routes.ts';
import { PoolSignIn, type SignInOut } from './sign-in.ts';
import { MemberOverview } from './overview.ts';
import { MemberApply } from './apply.ts';
import { MemberServers } from './servers.ts';
import { MemberEarnings } from './earnings.ts';

const Unauthorized = z.object({ _tag: z.literal('Unauthorized') });

/** What the site keeps in the browser: the member's session. */
export const kept = makeLocalStorageDriver(Session, { prefix: 'pool-member:' });

export interface State {
  readonly regions: readonly Region[] | undefined; // from /config.json
  readonly configError: string | undefined;
  readonly session: Session | undefined;
  /** What every page acts with, once the regions and the session are both known. */
  readonly ctx: MemberCtx | undefined;
  readonly route: Route;
  readonly search: string; // the address's query, which names a region with ?region=
  readonly note: string | undefined; // why the member was signed out
}

export type Msg =
  | { readonly _tag: 'ConfigLoaded'; readonly regions: readonly Region[] }
  | { readonly _tag: 'ConfigFailed' }
  | { readonly _tag: 'Kept'; readonly result: StorageOutput<Session> }
  | { readonly _tag: 'SignedIn'; readonly out: SignInOut }
  | { readonly _tag: 'SignOut' }
  | { readonly _tag: 'PageSaid' }
  | { readonly _tag: 'Routed'; readonly location: RouteLocation };

const withSession = (s: State, session: Session | undefined): State => ({
  ...s,
  session,
  ctx: s.regions !== undefined && session !== undefined ? { regions: s.regions, token: session.token, address: session.subject } : undefined,
});

const forget: Command<Msg> = command(kept, { _tag: 'Remove', key: 'session' }, { key: 'session-write' });

export const PoolMemberSite = define<State, Msg>()('pool-member', {
  shadow: false,
  init: () => [
    { regions: undefined, configError: undefined, session: undefined, ctx: undefined, route: undefined, search: '', note: undefined },
    [
      get('/config.json', {
        schema: Config,
        onSuccess: (c): Msg => ({ _tag: 'ConfigLoaded', regions: c.regions }),
        onFailure: (): Msg => ({ _tag: 'ConfigFailed' }),
        key: 'config',
      }),
    ],
  ],
  // The kept session, now and whenever another tab signs in or out; and the address.
  subscriptions: () => [
    command(kept, { _tag: 'Watch', key: 'session' }, { key: 'session-watch', onSuccess: (result): Msg => ({ _tag: 'Kept', result }) }),
    listen((location): Msg => ({ _tag: 'Routed', location })),
  ],
  intent: {
    SignedIn: child(PoolSignIn, (out) => ({ _tag: 'SignedIn', out })),
    SignOut: true,
    // Every page says one thing: the session has ended.
    PageSaid: ({ detail }) => (Unauthorized.safeParse(detail).success ? { _tag: 'PageSaid' } : undefined),
  },
  update: {
    ConfigLoaded: (s, m) => withSession({ ...s, regions: m.regions, configError: undefined }, s.session),
    ConfigFailed: (s) => ({ ...s, configError: 'The site has no /config.json naming the pool’s regions.' }),
    Kept: (s, m) => {
      if (m.result._tag !== 'StorageChanged' && m.result._tag !== 'StorageValue') {
        return s;
      }
      const found = m.result.entry.found ? m.result.entry.value : undefined;
      const session = found?.role === 'wallet' ? found : undefined;
      return session?.token === s.session?.token ? s : withSession(s, session);
    },
    SignedIn: (s, m) => [
      withSession({ ...s, note: undefined }, m.out.session),
      [command(kept, { _tag: 'Write', key: 'session', value: m.out.session }, { key: 'session-write' })],
    ],
    SignOut: (s) => [withSession({ ...s, note: undefined }, undefined), [forget]],
    PageSaid: (s) => [withSession({ ...s, note: 'Your session has ended. Sign in again.' }, undefined), [forget]],
    Routed: (s, m) => {
      const route = pages.match(m.location.href);
      return [{ ...s, route, search: m.location.search }, [setHead({ title: `${titleOf(route)} · Open Pool members`, robots: 'noindex' })]];
    },
  },
  view: (s, i) => html`
    <header>
      <p class="site">Open Pool members</p>
      ${s.session === undefined
        ? nothing
        : html`${nav(s.route)}
            <p class="who">Signed in as <code>${s.session.subject}</code></p>
            <button type="button" data-intent=${i.SignOut}>Sign out</button>`}
    </header>
    <main>${body(s, i)}</main>
  `,
});

function body(s: State, i: { readonly SignedIn: string; readonly PageSaid: string }): TemplateResult {
  if (s.configError !== undefined) {
    return html`<p role="alert">${s.configError}</p>`;
  }
  if (s.regions === undefined) {
    return html`<p class="muted">Finding the pool’s regions…</p>`;
  }
  if (s.ctx === undefined) {
    return html`
      ${s.note === undefined ? nothing : html`<p role="alert">${s.note}</p>`}
      <member-sign-in .regions=${s.regions} data-intent=${i.SignedIn}></member-sign-in>
    `;
  }
  return page(s.route, s.ctx, s.search, i.PageSaid);
}

const navItems = [
  ['overview', 'Overview'],
  ['servers', 'Servers'],
  ['earnings', 'Earnings'],
  ['apply', 'Apply'],
] as const;

function nav(route: Route): TemplateResult {
  const current = route?.name;
  return html`<nav aria-label="Pages">
    ${navItems.map(([name, label]) => html`<a href=${pages.href(name, {})} aria-current=${current === name ? 'page' : nothing}>${label}</a>`)}
  </nav>`;
}

/** The page the address names, acting with ctx. */
function page(route: Route, ctx: MemberCtx, search: string, said: string): TemplateResult {
  switch (route?.name) {
    case 'overview':
      return html`<member-overview .ctx=${ctx} data-intent=${said}></member-overview>`;
    case 'servers':
      return html`<member-servers .ctx=${ctx} data-intent=${said}></member-servers>`;
    case 'earnings':
      return html`<member-earnings .ctx=${ctx} data-intent=${said}></member-earnings>`;
    case 'apply': {
      const region = regionOf(ctx.regions, search)?.id;
      // Each region the address names starts the form afresh.
      return html`${each([region ?? ''], (k) => k, () => html`<member-apply .ctx=${ctx} .region=${region} data-intent=${said}></member-apply>`)}`;
    }
    default:
      return html`
        <h1>There is no page at this address</h1>
        <p><a href=${pages.href('overview', {})}>See your overview.</a></p>
      `;
  }
}

// The pages' modules register their elements when imported.
void [MemberOverview, MemberApply, MemberServers, MemberEarnings];
