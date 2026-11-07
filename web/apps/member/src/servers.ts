// A member's servers in each region, as the pool's fleet sees them now:
// whether a relay holds each one's tunnel, what it runs and in which
// rotation, and the tests relays ran on it. A new credential is shown once,
// with the command that starts the fleet agent with it. A member also asks
// for another server here, and sees the servers they asked for.
import { define, type Command } from '@gyral/core';
import { MemberCredential, MemberServer, MemberServerStateList, ServerRequest, ServerRequestList, TestResultList } from '@lfm/contracts';
import type { MemberServerState, TestResult } from '@lfm/contracts';
import { answered, asking, call, failed, type Answers, type Region } from '@lfm/regions';
import { pageProps, type MemberCtx, type PageOut, type PageProps } from './ctx.ts';
import { unauthorized } from './session.ts';
import { view } from './servers-view.ts';

/** The ask-for-a-server form of one region, bound to state. */
export interface Ask {
  readonly label: string;
  readonly model: string;
  readonly count: string;
  readonly busy: boolean;
  readonly error: string | undefined;
}
const emptyAsk: Ask = { label: '', model: '', count: '1', busy: false, error: undefined };

export interface State {
  /** Each region's servers; null where the wallet is not a member, or is banned. */
  readonly servers: Answers<readonly MemberServerState[] | null>;
  readonly notMember: Readonly<Record<string, string>>; // why, by region
  readonly requests: Answers<readonly ServerRequest[]>;
  /** Each server's recent tests, by card; a string says why they could not be read. */
  readonly tests: Readonly<Record<string, readonly TestResult[] | string>>;
  readonly confirming: string | undefined; // the card whose credential the member is about to replace
  readonly removing: string | undefined; // the card the member is about to remove
  readonly busy: Readonly<Record<string, boolean>>;
  readonly errors: Readonly<Record<string, string>>;
  /** A credential just issued: shown this once, until the member says they saved it. */
  readonly issued: { readonly label: string; readonly credential: MemberCredential } | undefined;
  readonly asks: Readonly<Record<string, Ask>>;
}

export type Msg =
  | { readonly _tag: 'Listed'; readonly region: string; readonly servers: readonly MemberServerState[] }
  | { readonly _tag: 'NotMember'; readonly region: string; readonly reason: string }
  | { readonly _tag: 'ListFailed'; readonly region: string; readonly reason: string; readonly status: number }
  | { readonly _tag: 'Requests'; readonly region: string; readonly requests: readonly ServerRequest[] }
  | { readonly _tag: 'RequestsFailed'; readonly region: string; readonly reason: string; readonly status: number }
  | { readonly _tag: 'Tests'; readonly key: string; readonly results: readonly TestResult[] }
  | { readonly _tag: 'TestsFailed'; readonly key: string; readonly reason: string; readonly status: number }
  | { readonly _tag: 'StartReplace'; readonly key: string }
  | { readonly _tag: 'CancelReplace' }
  | { readonly _tag: 'Replace' }
  | { readonly _tag: 'Issued'; readonly key: string; readonly label: string; readonly credential: MemberCredential }
  | { readonly _tag: 'ReplaceFailed'; readonly key: string; readonly reason: string; readonly status: number }
  | { readonly _tag: 'Saved' }
  | { readonly _tag: 'StartRemove'; readonly key: string }
  | { readonly _tag: 'CancelRemove' }
  | { readonly _tag: 'Remove' }
  | { readonly _tag: 'Removed'; readonly key: string; readonly region: string }
  | { readonly _tag: 'RemoveFailed'; readonly key: string; readonly reason: string; readonly status: number }
  | { readonly _tag: 'AskEdited'; readonly region: string; readonly field: 'label' | 'model' | 'count'; readonly value: string }
  | { readonly _tag: 'Ask'; readonly region: string }
  | { readonly _tag: 'Asked'; readonly region: string; readonly request: ServerRequest }
  | { readonly _tag: 'AskFailed'; readonly region: string; readonly reason: string; readonly status: number };

/** A server's card: its region and its id. */
export const serverKey = (region: string, id: string): string => `${region}/${id}`;

const list = (ctx: MemberCtx, r: Region): Command<Msg> =>
  call(r, ctx.token, 'GET', '/v1/me/servers', {
    schema: MemberServerStateList,
    onSuccess: (l): Msg => ({ _tag: 'Listed', region: r.id, servers: l.servers }),
    // 403: not a member here, or banned; the pool says which.
    onFailure: (reason, status): Msg => (status === 403 ? { _tag: 'NotMember', region: r.id, reason } : { _tag: 'ListFailed', region: r.id, reason, status }),
    key: `servers:${r.id}`,
  });

const requests = (ctx: MemberCtx, r: Region): Command<Msg> =>
  call(r, ctx.token, 'GET', '/v1/me/server-requests', {
    schema: ServerRequestList,
    onSuccess: (l): Msg => ({ _tag: 'Requests', region: r.id, requests: l.requests }),
    onFailure: (reason, status): Msg =>
      status === 403 ? { _tag: 'Requests', region: r.id, requests: [] } : { _tag: 'RequestsFailed', region: r.id, reason, status },
    key: `requests:${r.id}`,
  });

const tests = (ctx: MemberCtx, r: Region, server: string): Command<Msg> => {
  const key = serverKey(r.id, server);
  return call(r, ctx.token, 'GET', `/v1/me/servers/${encodeURIComponent(server)}/test-results`, {
    schema: TestResultList,
    onSuccess: (l): Msg => ({ _tag: 'Tests', key, results: l.results }),
    onFailure: (reason, status): Msg => ({ _tag: 'TestsFailed', key, reason, status }),
    key: `tests:${key}`,
  });
};

const regionNamed = (ctx: MemberCtx, id: string): Region | undefined => ctx.regions.find((r) => r.id === id);

/** The card's region and server, while the region shows it. */
function find(s: State, ctx: MemberCtx, key: string): { readonly region: Region; readonly server: MemberServerState } | undefined {
  for (const region of ctx.regions) {
    const a = s.servers[region.id];
    const server = a?._tag === 'Answered' ? a.value?.find((x) => serverKey(region.id, x.server.id) === key) : undefined;
    if (server !== undefined) {
      return { region, server };
    }
  }
  return undefined;
}

const without = <T>(r: Readonly<Record<string, T>>, key: string): Readonly<Record<string, T>> => {
  const { [key]: _, ...rest } = r;
  return rest;
};

const askFields = ['label', 'model', 'count'] as const;

export const MemberServers = define<State, Msg, PageProps, PageOut>()('member-servers', {
  shadow: false,
  props: pageProps,
  init: (p) => [
    {
      servers: asking(p.ctx.regions), notMember: {}, requests: asking(p.ctx.regions), tests: {}, confirming: undefined, removing: undefined,
      busy: {}, errors: {},
      issued: undefined, asks: Object.fromEntries(p.ctx.regions.map((r) => [r.id, emptyAsk])),
    },
    p.ctx.regions.flatMap((r) => [list(p.ctx, r), requests(p.ctx, r)]),
  ],
  intent: {
    StartReplace: ({ target }) => ({ _tag: 'StartReplace', key: target.getAttribute('data-key') ?? '' }),
    CancelReplace: true,
    Replace: true,
    Saved: true,
    StartRemove: ({ target }) => ({ _tag: 'StartRemove', key: target.getAttribute('data-key') ?? '' }),
    CancelRemove: true,
    Remove: true,
    AskEdited: ({ target, value }) => {
      const region = target.getAttribute('data-region');
      const field = askFields.find((f) => f === target.getAttribute('name'));
      return region === null || field === undefined ? undefined : { _tag: 'AskEdited', region, field, value: value ?? '' };
    },
    Ask: ({ target }) => {
      const region = target.getAttribute('data-region');
      return region === null ? undefined : { _tag: 'Ask', region };
    },
  },
  update: {
    Listed: (s, m, { props }) => {
      const r = regionNamed(props.ctx, m.region);
      return [
        { ...s, servers: answered(s.servers, m.region, m.servers), notMember: without(s.notMember, m.region) },
        r === undefined ? [] : m.servers.map((x) => tests(props.ctx, r, x.server.id)),
      ];
    },
    NotMember: (s, m) => ({ ...s, servers: answered(s.servers, m.region, null), notMember: { ...s.notMember, [m.region]: m.reason } }),
    ListFailed: (s, m) => [{ ...s, servers: failed(s.servers, m.region, m.reason) }, unauthorized(m.status)],
    Requests: (s, m) => ({ ...s, requests: answered(s.requests, m.region, m.requests) }),
    RequestsFailed: (s, m) => [{ ...s, requests: failed(s.requests, m.region, m.reason) }, unauthorized(m.status)],
    Tests: (s, m) => ({ ...s, tests: { ...s.tests, [m.key]: m.results } }),
    TestsFailed: (s, m) => [{ ...s, tests: { ...s.tests, [m.key]: m.reason } }, unauthorized(m.status)],
    StartReplace: (s, m) => ({ ...s, confirming: m.key, errors: without(s.errors, m.key) }),
    CancelReplace: (s) => ({ ...s, confirming: undefined }),
    Replace: (s, _m, { props }) => {
      const key = s.confirming;
      const found = key === undefined ? undefined : find(s, props.ctx, key);
      if (key === undefined || found === undefined || s.busy[key] === true) {
        return s;
      }
      const label = found.server.server.label;
      return [
        { ...s, busy: { ...s.busy, [key]: true } },
        [
          call(found.region, props.ctx.token, 'POST', `/v1/me/servers/${encodeURIComponent(found.server.server.id)}/credential`, {
            body: {},
            schema: MemberCredential,
            onSuccess: (credential): Msg => ({ _tag: 'Issued', key, label, credential }),
            onFailure: (reason, status): Msg => ({ _tag: 'ReplaceFailed', key, reason, status }),
            key: `credential:${key}`,
          }),
        ],
      ];
    },
    Issued: (s, m) => ({ ...s, busy: without(s.busy, m.key), confirming: undefined, issued: { label: m.label, credential: m.credential } }),
    ReplaceFailed: (s, m) => [
      { ...s, busy: without(s.busy, m.key), confirming: undefined, errors: { ...s.errors, [m.key]: m.reason } },
      unauthorized(m.status),
    ],
    // The credential is gone from the page once the member has saved it.
    Saved: (s) => ({ ...s, issued: undefined }),
    StartRemove: (s, m) => ({ ...s, removing: m.key, errors: without(s.errors, m.key) }),
    CancelRemove: (s) => ({ ...s, removing: undefined }),
    Remove: (s, _m, { props }) => {
      const key = s.removing;
      const found = key === undefined ? undefined : find(s, props.ctx, key);
      if (key === undefined || found === undefined || s.busy[key] === true) {
        return s;
      }
      return [
        { ...s, busy: { ...s.busy, [key]: true } },
        [
          call(found.region, props.ctx.token, 'POST', `/v1/me/servers/${encodeURIComponent(found.server.server.id)}/retire`, {
            body: {},
            schema: MemberServer,
            onSuccess: (): Msg => ({ _tag: 'Removed', key, region: found.region.id }),
            onFailure: (reason, status): Msg => ({ _tag: 'RemoveFailed', key, reason, status }),
            key: `remove:${key}`,
          }),
        ],
      ];
    },
    // The region's servers as the pool now holds them, the removed one retired.
    Removed: (s, m, { props }) => {
      const r = regionNamed(props.ctx, m.region);
      return [{ ...s, busy: without(s.busy, m.key), removing: undefined }, r === undefined ? [] : [list(props.ctx, r)]];
    },
    RemoveFailed: (s, m) => [
      { ...s, busy: without(s.busy, m.key), removing: undefined, errors: { ...s.errors, [m.key]: m.reason } },
      unauthorized(m.status),
    ],
    AskEdited: (s, m) => {
      const ask = s.asks[m.region];
      return ask === undefined ? s : { ...s, asks: { ...s.asks, [m.region]: { ...ask, [m.field]: m.value, error: undefined } } };
    },
    Ask: (s, m, { props }) => {
      const ask = s.asks[m.region];
      const r = regionNamed(props.ctx, m.region);
      if (ask === undefined || r === undefined || ask.busy) {
        return s;
      }
      return [
        { ...s, asks: { ...s.asks, [m.region]: { ...ask, busy: true, error: undefined } } },
        [
          call(r, props.ctx.token, 'POST', '/v1/me/servers', {
            body: { label: ask.label.trim(), gpus: [{ model: ask.model.trim(), count: Number(ask.count) }] },
            schema: ServerRequest,
            onSuccess: (request): Msg => ({ _tag: 'Asked', region: r.id, request }),
            onFailure: (reason, status): Msg => ({ _tag: 'AskFailed', region: r.id, reason, status }),
            key: `ask:${r.id}`,
          }),
        ],
      ];
    },
    Asked: (s, m, { props }) => {
      const r = regionNamed(props.ctx, m.region);
      return [{ ...s, asks: { ...s.asks, [m.region]: emptyAsk } }, r === undefined ? [] : [requests(props.ctx, r)]];
    },
    AskFailed: (s, m) => {
      const ask = s.asks[m.region] ?? emptyAsk;
      return [{ ...s, asks: { ...s.asks, [m.region]: { ...ask, busy: false, error: m.reason } } }, unauthorized(m.status)];
    },
  },
  view,
});
