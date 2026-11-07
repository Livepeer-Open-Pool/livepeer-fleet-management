// Applications: every region's, of the status the operator picks, or one
// application, from the link the pool mails. A pending one is approved with
// the deployments each of its servers runs, or rejected with a reason. Each
// card has its own request in flight.
import { define, prop, type Command } from '@gyral/core';
import { Application, ApplicationList, DeploymentList, Member, type Deployment } from '@lfm/contracts';
import { z } from 'zod';
import {
  answered, asking, call, failed, pageProps, unauthorized, type Answers, type Ctx, type PageOut, type Region,
} from '@lfm/regions';
import { cardKey, parseChoice, toggle, type Choice } from './decide.ts';
import { view } from './applications-view.ts';

export type Show = 'pending' | 'approved' | 'rejected' | 'all';
const shows: readonly Show[] = ['pending', 'approved', 'rejected', 'all'];

/** One application in one region: what the mailed link names. */
export const Only = z.object({ region: z.string(), id: z.string() });
export type Only = z.infer<typeof Only>;

export interface Props {
  readonly ctx: Ctx;
  readonly only?: Only | undefined;
}

export interface State {
  readonly show: Show;
  readonly lists: Answers<readonly Application[]>;
  /** Each region's deployments, which an approval chooses from. */
  readonly deployments: Answers<readonly Deployment[]>;
  /** Each pending application's choice, by card: the deployments of each server, in order. */
  readonly chosen: Readonly<Record<string, readonly (readonly string[])[]>>;
  readonly rejecting: { readonly key: string; readonly reason: string } | undefined;
  readonly busy: Readonly<Record<string, boolean>>;
  readonly errors: Readonly<Record<string, string>>;
  readonly notice: string | undefined;
}

export type Msg =
  | { readonly _tag: 'Show'; readonly show: Show }
  | { readonly _tag: 'Listed'; readonly region: string; readonly applications: readonly Application[] }
  | { readonly _tag: 'ListFailed'; readonly region: string; readonly reason: string; readonly status: number }
  | { readonly _tag: 'DeploymentsListed'; readonly region: string; readonly deployments: readonly Deployment[] }
  | { readonly _tag: 'DeploymentsFailed'; readonly region: string; readonly reason: string; readonly status: number }
  | { readonly _tag: 'Choose'; readonly choice: Choice }
  | { readonly _tag: 'Approve'; readonly key: string }
  | { readonly _tag: 'Approved'; readonly key: string; readonly name: string }
  | { readonly _tag: 'StartReject'; readonly key: string }
  | { readonly _tag: 'ReasonEdited'; readonly value: string }
  | { readonly _tag: 'CancelReject' }
  | { readonly _tag: 'Reject' }
  | { readonly _tag: 'Rejected'; readonly key: string; readonly name: string }
  | { readonly _tag: 'Failed'; readonly key: string; readonly reason: string; readonly status: number };

const regionsOf = (p: Props): readonly Region[] =>
  p.only === undefined ? p.ctx.regions : p.ctx.regions.filter((r) => r.id === p.only?.region);

function list(p: Props, show: Show): Command<Msg>[] {
  return regionsOf(p).map((r) => {
    const onFailure = (reason: string, status: number): Msg => ({ _tag: 'ListFailed', region: r.id, reason, status });
    if (p.only !== undefined) {
      return call(r, p.ctx.token, 'GET', `/v1/applications/${encodeURIComponent(p.only.id)}`, {
        schema: Application, onSuccess: (a): Msg => ({ _tag: 'Listed', region: r.id, applications: [a] }), onFailure, key: `list:${r.id}`,
      });
    }
    return call(r, p.ctx.token, 'GET', `/v1/applications${show === 'all' ? '' : `?status=${show}`}`, {
      schema: ApplicationList, onSuccess: (l): Msg => ({ _tag: 'Listed', region: r.id, applications: l.applications }), onFailure,
      key: `list:${r.id}`,
    });
  });
}

const deployments = (p: Props): Command<Msg>[] =>
  regionsOf(p).map((r) =>
    call(r, p.ctx.token, 'GET', '/fleet/v1/deployments', {
      schema: DeploymentList,
      onSuccess: (l): Msg => ({ _tag: 'DeploymentsListed', region: r.id, deployments: l.deployments }),
      onFailure: (reason, status): Msg => ({ _tag: 'DeploymentsFailed', region: r.id, reason, status }),
      key: `deployments:${r.id}`,
    }),
  );

/** The application a card shows, and its region. */
function find(s: State, p: Props, key: string): { readonly region: Region; readonly app: Application } | undefined {
  for (const region of regionsOf(p)) {
    const a = s.lists[region.id];
    const app = a?._tag === 'Answered' ? a.value.find((x) => cardKey(region.id, x.id) === key) : undefined;
    if (app !== undefined) {
      return { region, app };
    }
  }
  return undefined;
}

const settle = (s: State, key: string): State => {
  const { [key]: _b, ...busy } = s.busy;
  return { ...s, busy };
};

const props = { ...pageProps, only: prop.value(Only) };

export const PoolApplications = define<State, Msg, Props, PageOut>()('pool-applications', {
  shadow: false,
  props,
  init: (p) => [
    {
      show: 'pending', lists: asking(regionsOf(p)), deployments: asking(regionsOf(p)), chosen: {}, rejecting: undefined, busy: {},
      errors: {}, notice: undefined,
    },
    [...list(p, 'pending'), ...deployments(p)],
  ],
  intent: {
    Show: ({ value }) => {
      const show = shows.find((x) => x === value);
      return show === undefined ? undefined : { _tag: 'Show', show };
    },
    Choose: (input) => {
      const choice = parseChoice(input);
      return choice === undefined ? undefined : { _tag: 'Choose', choice };
    },
    Approve: ({ target }) => ({ _tag: 'Approve', key: target.getAttribute('data-key') ?? '' }),
    StartReject: ({ target }) => ({ _tag: 'StartReject', key: target.getAttribute('data-key') ?? '' }),
    ReasonEdited: ({ value }) => ({ _tag: 'ReasonEdited', value: value ?? '' }),
    CancelReject: true,
    Reject: true,
  },
  update: {
    Show: (s, m, { props: p }) => [{ ...s, show: m.show, lists: asking(regionsOf(p)), notice: undefined }, list(p, m.show)],
    Listed: (s, m) => ({ ...s, lists: answered(s.lists, m.region, m.applications) }),
    ListFailed: (s, m) => [{ ...s, lists: failed(s.lists, m.region, m.reason) }, unauthorized(m.status)],
    DeploymentsListed: (s, m) => ({ ...s, deployments: answered(s.deployments, m.region, m.deployments) }),
    DeploymentsFailed: (s, m) => [{ ...s, deployments: failed(s.deployments, m.region, m.reason) }, unauthorized(m.status)],
    Choose: (s, m) => ({ ...s, chosen: toggle(s.chosen, m.choice) }),
    Approve: (s, m, { props: p }) => {
      const found = find(s, p, m.key);
      if (found === undefined || s.busy[m.key] === true) {
        return s;
      }
      const choice = s.chosen[m.key] ?? [];
      const { [m.key]: _e, ...errors } = s.errors;
      return [
        { ...s, busy: { ...s.busy, [m.key]: true }, errors, notice: undefined },
        [
          call(found.region, p.ctx.token, 'POST', `/v1/applications/${encodeURIComponent(found.app.id)}/approve`, {
            body: { servers: found.app.servers.map((_, n) => ({ deployments: choice[n] ?? [] })) },
            schema: Member,
            onSuccess: (): Msg => ({ _tag: 'Approved', key: m.key, name: `${found.app.display_name} in ${found.region.name}` }),
            onFailure: (reason, status): Msg => ({ _tag: 'Failed', key: m.key, reason, status }),
            key: `card:${m.key}`,
          }),
        ],
      ];
    },
    Approved: (s, m, { props: p }) => [{ ...settle(s, m.key), notice: `Approved ${m.name}.` }, list(p, s.show)],
    StartReject: (s, m) => ({ ...s, rejecting: { key: m.key, reason: '' } }),
    ReasonEdited: (s, m) => (s.rejecting === undefined ? s : { ...s, rejecting: { ...s.rejecting, reason: m.value } }),
    CancelReject: (s) => ({ ...s, rejecting: undefined }),
    Reject: (s, _m, { props: p }) => {
      const r = s.rejecting;
      const found = r === undefined ? undefined : find(s, p, r.key);
      if (r === undefined || found === undefined || r.reason.trim() === '' || s.busy[r.key] === true) {
        return s;
      }
      return [
        { ...s, busy: { ...s.busy, [r.key]: true }, notice: undefined },
        [
          call(found.region, p.ctx.token, 'POST', `/v1/applications/${encodeURIComponent(found.app.id)}/reject`, {
            body: { reason: r.reason.trim() },
            schema: Application,
            onSuccess: (): Msg => ({ _tag: 'Rejected', key: r.key, name: `${found.app.display_name} in ${found.region.name}` }),
            onFailure: (reason, status): Msg => ({ _tag: 'Failed', key: r.key, reason, status }),
            key: `card:${r.key}`,
          }),
        ],
      ];
    },
    Rejected: (s, m, { props: p }) => [{ ...settle(s, m.key), rejecting: undefined, notice: `Rejected ${m.name}.` }, list(p, s.show)],
    Failed: (s, m) => [{ ...settle(s, m.key), errors: { ...s.errors, [m.key]: m.reason } }, unauthorized(m.status)],
  },
  view,
});

