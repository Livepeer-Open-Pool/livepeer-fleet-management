// Members' requests for another server: every region's waiting ones, or one
// request, from the link the pool mails. One is approved with the
// deployments its server runs, or declined with a reason. Each card has its
// own request in flight.
import { define, prop, type Command } from '@gyral/core';
import { DeploymentList, MemberList, MemberServer, ServerRequest, ServerRequestList, type Deployment, type Member } from '@lfm/contracts';
import {
  answered, asking, call, failed, pageProps, unauthorized, type Answers, type Ctx, type PageOut, type Region,
} from './regions.ts';
import { Only } from './applications.ts';
import { cardKey, parseChoice, toggle, type Choice } from './decide.ts';
import { view } from './requests-view.ts';

export interface Props {
  readonly ctx: Ctx;
  readonly only?: Only | undefined;
}

export interface State {
  readonly lists: Answers<readonly ServerRequest[]>;
  /** Each region's members, to name who asks. */
  readonly members: Answers<readonly Member[]>;
  readonly deployments: Answers<readonly Deployment[]>;
  readonly chosen: Readonly<Record<string, readonly (readonly string[])[]>>;
  readonly declining: { readonly key: string; readonly reason: string } | undefined;
  readonly busy: Readonly<Record<string, boolean>>;
  readonly errors: Readonly<Record<string, string>>;
  readonly notice: string | undefined;
}

export type Msg =
  | { readonly _tag: 'Listed'; readonly region: string; readonly requests: readonly ServerRequest[] }
  | { readonly _tag: 'ListFailed'; readonly region: string; readonly reason: string; readonly status: number }
  | { readonly _tag: 'MembersListed'; readonly region: string; readonly members: readonly Member[] }
  | { readonly _tag: 'MembersFailed'; readonly region: string; readonly reason: string; readonly status: number }
  | { readonly _tag: 'DeploymentsListed'; readonly region: string; readonly deployments: readonly Deployment[] }
  | { readonly _tag: 'DeploymentsFailed'; readonly region: string; readonly reason: string; readonly status: number }
  | { readonly _tag: 'Choose'; readonly choice: Choice }
  | { readonly _tag: 'Approve'; readonly key: string }
  | { readonly _tag: 'Approved'; readonly key: string; readonly what: string }
  | { readonly _tag: 'StartDecline'; readonly key: string }
  | { readonly _tag: 'ReasonEdited'; readonly value: string }
  | { readonly _tag: 'CancelDecline' }
  | { readonly _tag: 'Decline' }
  | { readonly _tag: 'Declined'; readonly key: string; readonly what: string }
  | { readonly _tag: 'Failed'; readonly key: string; readonly reason: string; readonly status: number };

export const regionsOf = (p: Props): readonly Region[] =>
  p.only === undefined ? p.ctx.regions : p.ctx.regions.filter((r) => r.id === p.only?.region);

function ask(p: Props): Command<Msg>[] {
  return regionsOf(p).flatMap((r) => {
    const onFailure = (reason: string, status: number): Msg => ({ _tag: 'ListFailed', region: r.id, reason, status });
    const listed = (requests: readonly ServerRequest[]): Msg => ({ _tag: 'Listed', region: r.id, requests });
    return [
      // The pool lists requests but serves none alone: the link's is picked from the list.
      call(r, p.ctx.token, 'GET', p.only === undefined ? '/v1/server-requests?status=pending' : '/v1/server-requests', {
        schema: ServerRequestList,
        onSuccess: (l) => listed(p.only === undefined ? l.requests : l.requests.filter((x) => x.id === p.only?.id)),
        onFailure,
        key: `list:${r.id}`,
      }),
      call(r, p.ctx.token, 'GET', '/v1/members', {
        schema: MemberList,
        onSuccess: (l): Msg => ({ _tag: 'MembersListed', region: r.id, members: l.members }),
        onFailure: (reason, status): Msg => ({ _tag: 'MembersFailed', region: r.id, reason, status }),
        key: `members:${r.id}`,
      }),
    ];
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

/** Who asked: the member's name where the region named its members, else their id. */
export function asker(s: State, region: string, memberId: string): string {
  const a = s.members[region];
  const member = a?._tag === 'Answered' ? a.value.find((m) => m.id === memberId) : undefined;
  return member?.display_name ?? `member ${memberId}`;
}

function find(s: State, p: Props, key: string): { readonly region: Region; readonly request: ServerRequest } | undefined {
  for (const region of regionsOf(p)) {
    const a = s.lists[region.id];
    const request = a?._tag === 'Answered' ? a.value.find((x) => cardKey(region.id, x.id) === key) : undefined;
    if (request !== undefined) {
      return { region, request };
    }
  }
  return undefined;
}

const settle = (s: State, key: string): State => {
  const { [key]: _b, ...busy } = s.busy;
  return { ...s, busy };
};

const what = (s: State, region: Region, r: ServerRequest): string => `${r.server.label} for ${asker(s, region.id, r.member_id)} in ${region.name}`;

export const PoolRequests = define<State, Msg, Props, PageOut>()('pool-requests', {
  shadow: false,
  props: { ...pageProps, only: prop.value(Only) },
  init: (p) => [
    {
      lists: asking(regionsOf(p)), members: asking(regionsOf(p)), deployments: asking(regionsOf(p)), chosen: {}, declining: undefined,
      busy: {}, errors: {}, notice: undefined,
    },
    [...ask(p), ...deployments(p)],
  ],
  intent: {
    Choose: (input) => {
      const choice = parseChoice(input);
      return choice === undefined ? undefined : { _tag: 'Choose', choice };
    },
    Approve: ({ target }) => ({ _tag: 'Approve', key: target.getAttribute('data-key') ?? '' }),
    StartDecline: ({ target }) => ({ _tag: 'StartDecline', key: target.getAttribute('data-key') ?? '' }),
    ReasonEdited: ({ value }) => ({ _tag: 'ReasonEdited', value: value ?? '' }),
    CancelDecline: true,
    Decline: true,
  },
  update: {
    Listed: (s, m) => ({ ...s, lists: answered(s.lists, m.region, m.requests) }),
    ListFailed: (s, m) => [{ ...s, lists: failed(s.lists, m.region, m.reason) }, unauthorized(m.status)],
    MembersListed: (s, m) => ({ ...s, members: answered(s.members, m.region, m.members) }),
    MembersFailed: (s, m) => [{ ...s, members: failed(s.members, m.region, m.reason) }, unauthorized(m.status)],
    DeploymentsListed: (s, m) => ({ ...s, deployments: answered(s.deployments, m.region, m.deployments) }),
    DeploymentsFailed: (s, m) => [{ ...s, deployments: failed(s.deployments, m.region, m.reason) }, unauthorized(m.status)],
    Choose: (s, m) => ({ ...s, chosen: toggle(s.chosen, m.choice) }),
    Approve: (s, m, { props: p }) => {
      const found = find(s, p, m.key);
      if (found === undefined || s.busy[m.key] === true) {
        return s;
      }
      const { [m.key]: _e, ...errors } = s.errors;
      return [
        { ...s, busy: { ...s.busy, [m.key]: true }, errors, notice: undefined },
        [
          call(found.region, p.ctx.token, 'POST', `/v1/server-requests/${encodeURIComponent(found.request.id)}/approve`, {
            body: { deployments: s.chosen[m.key]?.[0] ?? [] },
            schema: MemberServer,
            onSuccess: (): Msg => ({ _tag: 'Approved', key: m.key, what: what(s, found.region, found.request) }),
            onFailure: (reason, status): Msg => ({ _tag: 'Failed', key: m.key, reason, status }),
            key: `card:${m.key}`,
          }),
        ],
      ];
    },
    Approved: (s, m, { props: p }) => [{ ...settle(s, m.key), notice: `Approved ${m.what}.` }, ask(p)],
    StartDecline: (s, m) => ({ ...s, declining: { key: m.key, reason: '' } }),
    ReasonEdited: (s, m) => (s.declining === undefined ? s : { ...s, declining: { ...s.declining, reason: m.value } }),
    CancelDecline: (s) => ({ ...s, declining: undefined }),
    Decline: (s, _m, { props: p }) => {
      const d = s.declining;
      const found = d === undefined ? undefined : find(s, p, d.key);
      if (d === undefined || found === undefined || d.reason.trim() === '' || s.busy[d.key] === true) {
        return s;
      }
      return [
        { ...s, busy: { ...s.busy, [d.key]: true }, notice: undefined },
        [
          call(found.region, p.ctx.token, 'POST', `/v1/server-requests/${encodeURIComponent(found.request.id)}/decline`, {
            body: { reason: d.reason.trim() },
            schema: ServerRequest,
            onSuccess: (): Msg => ({ _tag: 'Declined', key: d.key, what: what(s, found.region, found.request) }),
            onFailure: (reason, status): Msg => ({ _tag: 'Failed', key: d.key, reason, status }),
            key: `card:${d.key}`,
          }),
        ],
      ];
    },
    Declined: (s, m, { props: p }) => [{ ...settle(s, m.key), declining: undefined, notice: `Declined ${m.what}.` }, ask(p)],
    Failed: (s, m) => [{ ...settle(s, m.key), errors: { ...s.errors, [m.key]: m.reason } }, unauthorized(m.status)],
  },
  view,
});
