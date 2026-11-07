// The admin site's shell: it finds the regions in /config.json, signs the
// operator in, keeps the session in the browser, and hands every page the
// regions and the session's token. The fleet pages get a session of their
// own: one region's pool, which forwards their calls to its fleet control.
// Page-level content, so light DOM: the document's stylesheet styles it.
import { child, command, define, each, html, nothing, type Command, type TemplateResult } from '@gyral/core';
import { get } from '@gyral/http';
import { makeLocalStorageDriver, type StorageOutput } from '@gyral/core/storage';
import { listen, setHead, type RouteLocation } from '@gyral/router';
import { Session } from '@lfm/contracts';
import { z } from 'zod';
import { FleetDeployments, FleetServers, FleetTestFiles, FleetUsage, type PageOut as FleetOut } from '@lfm/fleet-pages';
import { Config, regionOf, type Ctx, type PageOut, type Region } from '@lfm/regions';
import { pages, titleOf, type Route } from './routes.ts';
import { PoolSignIn, type SignInOut } from './sign-in.ts';
import { PoolOverview } from './overview.ts';
import { PoolApplications } from './applications.ts';
import { PoolRequests } from './requests.ts';
import { PoolMember, PoolMembers } from './members.ts';
import { PoolPayout, PoolPayouts } from './payouts.ts';
import { PoolTerms } from './terms.ts';
import { PoolSettings } from './settings.ts';
import { PoolAudit } from './audit.ts';

const Unauthorized = z.object({ _tag: z.literal('Unauthorized') });

/** What the site keeps in the browser: the operator's session. */
export const kept = makeLocalStorageDriver(Session, { prefix: 'pool-admin:' });

export interface State {
  readonly regions: readonly Region[] | undefined; // from /config.json
  readonly configError: string | undefined;
  readonly session: Session | undefined;
  /** What every page acts with, once the regions and the session are both known. */
  readonly ctx: Ctx | undefined;
  readonly route: Route;
  readonly search: string; // the address's query, which names a region with ?region=
  readonly note: string | undefined; // why the operator was signed out
}

export type Msg =
  | { readonly _tag: 'ConfigLoaded'; readonly regions: readonly Region[] }
  | { readonly _tag: 'ConfigFailed' }
  | { readonly _tag: 'Kept'; readonly result: StorageOutput<Session> }
  | { readonly _tag: 'SignedIn'; readonly out: SignInOut }
  | { readonly _tag: 'SignOut' }
  | { readonly _tag: 'PageSaid'; readonly out: PageOut | FleetOut }
  | { readonly _tag: 'Routed'; readonly location: RouteLocation };

/** The state with this session, and the context it makes once the regions are known. */
const withSession = (s: State, session: Session | undefined): State => ({
  ...s,
  session,
  ctx: s.regions !== undefined && session !== undefined ? { regions: s.regions, token: session.token } : undefined,
});

const forget: Command<Msg> = command(kept, { _tag: 'Remove', key: 'session' }, { key: 'session-write' });

export const PoolAdmin = define<State, Msg>()('pool-admin', {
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
    // Every page, the fleet pages too, says one thing: the session has ended.
    PageSaid: ({ detail }) => (Unauthorized.safeParse(detail).success ? { _tag: 'PageSaid', out: { _tag: 'Unauthorized' } } : undefined),
  },
  update: {
    ConfigLoaded: (s, m) => withSession({ ...s, regions: m.regions, configError: undefined }, s.session),
    ConfigFailed: (s) => ({ ...s, configError: 'The site has no /config.json naming the pool’s regions.' }),
    Kept: (s, m) => {
      if (m.result._tag !== 'StorageChanged' && m.result._tag !== 'StorageValue') {
        return s;
      }
      const found = m.result.entry.found ? m.result.entry.value : undefined;
      const session = found?.role === 'operator' ? found : undefined;
      return session?.token === s.session?.token ? s : withSession(s, session);
    },
    SignedIn: (s, m) => [
      withSession({ ...s, note: undefined }, m.out.session),
      [command(kept, { _tag: 'Write', key: 'session', value: m.out.session }, { key: 'session-write' })],
    ],
    SignOut: (s) => [withSession({ ...s, note: undefined }, undefined), [forget]],
    // A region no longer accepts the session: it has ended.
    PageSaid: (s) => [withSession({ ...s, note: 'Your session has ended. Sign in again.' }, undefined), [forget]],
    Routed: (s, m) => {
      const route = pages.match(m.location.href);
      return [{ ...s, route, search: m.location.search }, [setHead({ title: `${titleOf(route)} · Open Pool admin`, robots: 'noindex' })]];
    },
  },
  view: (s, i) => html`
    <header>
      <p class="site">Open Pool admin</p>
      ${s.session === undefined
        ? nothing
        : html`${nav(s.route)}
            <p class="who">Signed in as ${s.session.subject}</p>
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
      <pool-sign-in .regions=${s.regions} data-intent=${i.SignedIn}></pool-sign-in>
    `;
  }
  return page(s.route, s.ctx, s.search, i.PageSaid);
}

const navItems = [
  ['overview', 'Overview'],
  ['applications', 'Applications'],
  ['requests', 'Server requests'],
  ['members', 'Members'],
  ['payouts', 'Payouts'],
  ['terms', 'Terms'],
  ['settings', 'Settings'],
  ['audit', 'Audit'],
  ['servers', 'Servers'],
  ['deployments', 'Deployments'],
  ['usage', 'Usage'],
] as const;

function nav(route: Route): TemplateResult {
  const current = route?.name;
  return html`<nav aria-label="Pages">
    ${navItems.map(
      ([name, label]) => html`<a href=${pages.href(name, {})} aria-current=${current === name ? 'page' : nothing}>${label}</a>`,
    )}
  </nav>`;
}

/** The page the address names, acting with ctx. */
function page(route: Route, ctx: Ctx, search: string, said: string): TemplateResult {
  const region = regionOf(ctx.regions, search);
  switch (route?.name) {
    case 'overview':
      return html`<pool-overview .ctx=${ctx} data-intent=${said}></pool-overview>`;
    case 'applications':
      return html`<pool-applications .ctx=${ctx} data-intent=${said}></pool-applications>`;
    case 'application':
      return one(region, route.params.id, (r, id) => html`<pool-applications .ctx=${ctx} .only=${{ region: r.id, id }} data-intent=${said}></pool-applications>`);
    case 'requests':
      return html`<pool-requests .ctx=${ctx} data-intent=${said}></pool-requests>`;
    case 'request':
      return one(region, route.params.id, (r, id) => html`<pool-requests .ctx=${ctx} .only=${{ region: r.id, id }} data-intent=${said}></pool-requests>`);
    case 'members':
      return html`<pool-members .ctx=${ctx} data-intent=${said}></pool-members>`;
    case 'member':
      return one(region, route.params.id, (r, id) => html`<pool-member .ctx=${ctx} .at=${{ region: r.id, id }} data-intent=${said}></pool-member>`);
    case 'payouts':
      return html`<pool-payouts .ctx=${ctx} data-intent=${said}></pool-payouts>`;
    case 'payout':
      return one(region, route.params.monday, (r, id) => html`<pool-payout .ctx=${ctx} .at=${{ region: r.id, id }} data-intent=${said}></pool-payout>`);
    case 'terms':
      return html`<pool-terms .ctx=${ctx} data-intent=${said}></pool-terms>`;
    case 'settings':
      return html`<pool-settings .ctx=${ctx} data-intent=${said}></pool-settings>`;
    case 'audit':
      return html`<pool-audit .ctx=${ctx} data-intent=${said}></pool-audit>`;
    case 'servers':
    case 'deployments':
    case 'usage':
      return fleet(route.name, ctx, region ?? ctx.regions[0]!, said);
    default:
      return html`<p>The site has no page at this address. <a href=${pages.href('overview', {})}>See the overview.</a></p>`;
  }
}

/**
 * A page for one thing in one region, which the address must name. Each is
 * its own element, so moving to another thing starts the page afresh.
 */
function one(region: Region | undefined, id: string, body: (r: Region, id: string) => TemplateResult): TemplateResult {
  return region === undefined
    ? html`<p role="alert">The address names no region the site knows. Links the pool mails end in ?region= and the region’s id.</p>`
    : html`${each([`${region.id}/${id}`], (k) => k, () => body(region, id))}`;
}

/**
 * A fleet page for one region, through that region's pool. Each region's
 * page is its own element, so moving to another region starts it afresh.
 */
function fleet(name: 'servers' | 'deployments' | 'usage', ctx: Ctx, region: Region, said: string): TemplateResult {
  const session = { api: `${region.api.replace(/\/+$/, '')}/fleet`, token: ctx.token };
  return html`
    <nav aria-label="Regions" class="region-tabs">
      ${ctx.regions.map(
        (r) => html`<a href=${`${pages.href(name, {})}?region=${r.id}`} aria-current=${r.id === region.id ? 'page' : nothing}>${r.name}</a>`,
      )}
    </nav>
    <p class="muted">${region.name}’s fleet control, through its pool.</p>
    ${each(
      [region],
      (r) => `${name}:${r.id}`,
      () =>
        name === 'servers'
          ? html`<fleet-servers .session=${session} data-intent=${said}></fleet-servers>`
          : name === 'deployments'
            ? html`<fleet-deployments .session=${session} data-intent=${said}></fleet-deployments>
                <fleet-test-files .session=${session} data-intent=${said}></fleet-test-files>`
            : html`<fleet-usage .session=${session} data-intent=${said}></fleet-usage>`,
    )}
  `;
}

// The pages' modules register their elements when imported.
void [PoolOverview, PoolApplications, PoolRequests, PoolMembers, PoolMember, PoolPayouts, PoolPayout, PoolTerms, PoolSettings, PoolAudit];
void [FleetServers, FleetDeployments, FleetTestFiles, FleetUsage];
