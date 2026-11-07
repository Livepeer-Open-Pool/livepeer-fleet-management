// Payouts: every region's weeks and payout wallet, and one week's payout,
// where the operator leaves members out or puts them back, approves it, and
// puts failed payments back in line. Every change answers with the payout as
// the pool holds it, and the page shows that answer, success or failure.
import { define, html, prop, type Command } from '@gyral/core';
import { Payout, PayoutList, PayoutWallet } from '@lfm/contracts';
import { z } from 'zod';
import {
  answered, asking, call, failed, pageProps, regionNote, regionSections, unauthorized, type Answers, type Ctx, type PageOut, type PageProps,
  type Region,
} from '@lfm/regions';
import { payoutView, weeks } from './payouts-view.ts';

type ListState = { readonly lists: Answers<readonly Payout[]>; readonly wallets: Answers<PayoutWallet> };
type ListMsg =
  | { readonly _tag: 'Listed'; readonly region: string; readonly payouts: readonly Payout[] }
  | { readonly _tag: 'Wallet'; readonly region: string; readonly wallet: PayoutWallet }
  | { readonly _tag: 'Failed'; readonly what: 'lists' | 'wallets'; readonly region: string; readonly reason: string; readonly status: number };

const listAll = (ctx: Ctx): Command<ListMsg>[] =>
  ctx.regions.flatMap((r) => [
    call(r, ctx.token, 'GET', '/v1/payouts', {
      schema: PayoutList,
      onSuccess: (l): ListMsg => ({ _tag: 'Listed', region: r.id, payouts: l.payouts }),
      onFailure: (reason, status): ListMsg => ({ _tag: 'Failed', what: 'lists', region: r.id, reason, status }),
      key: `list:${r.id}`,
    }),
    call(r, ctx.token, 'GET', '/v1/payout-wallet', {
      schema: PayoutWallet,
      onSuccess: (wallet): ListMsg => ({ _tag: 'Wallet', region: r.id, wallet }),
      onFailure: (reason, status): ListMsg => ({ _tag: 'Failed', what: 'wallets', region: r.id, reason, status }),
      key: `wallet:${r.id}`,
    }),
  ]);

export const PoolPayouts = define<ListState, ListMsg, PageProps, PageOut>()('pool-payouts', {
  shadow: false,
  props: pageProps,
  init: (p) => [{ lists: asking(p.ctx.regions), wallets: asking(p.ctx.regions) }, listAll(p.ctx)],
  intent: {},
  update: {
    Listed: (s, m) => ({ ...s, lists: answered(s.lists, m.region, m.payouts) }),
    Wallet: (s, m) => ({ ...s, wallets: answered(s.wallets, m.region, m.wallet) }),
    Failed: (s, m) => [{ ...s, [m.what]: failed(s[m.what] as Answers<unknown>, m.region, m.reason) }, unauthorized(m.status)],
  },
  view: (s, _i, { props }) => html`
    <h1>Payouts</h1>
    ${regionNote(props.ctx.regions, s.lists, s.wallets)}
    ${regionSections(props.ctx.regions, s.lists, (r, payouts) => weeks(r, payouts, s.wallets[r.id]))}
  `,
});

/** One week in one region: what the address names. */
export const At = z.object({ region: z.string(), id: z.string() });
export type At = z.infer<typeof At>;

export interface OneProps {
  readonly ctx: Ctx;
  readonly at: At;
}

export interface OneState {
  readonly payout: Answers<Payout>;
  /** Lines the operator just ticked or unticked, until the pool answers: owner → included. */
  readonly pending: Readonly<Record<string, boolean>>;
  readonly confirming: boolean; // the approval dialog is open
  readonly busy: boolean; // approving or retrying
  readonly error: string | undefined;
}

export type OneMsg =
  | { readonly _tag: 'Got'; readonly payout: Payout }
  | { readonly _tag: 'GetFailed'; readonly reason: string; readonly status: number }
  | { readonly _tag: 'Decide'; readonly owner: string; readonly included: boolean }
  | { readonly _tag: 'Decided'; readonly owner: string; readonly payout: Payout }
  | { readonly _tag: 'DecideFailed'; readonly owner: string; readonly reason: string; readonly status: number }
  | { readonly _tag: 'StartApprove' }
  | { readonly _tag: 'CancelApprove' }
  | { readonly _tag: 'Approve' }
  | { readonly _tag: 'Retry' }
  | { readonly _tag: 'Changed'; readonly payout: Payout }
  | { readonly _tag: 'ChangeFailed'; readonly reason: string; readonly status: number };

export const regionAt = (p: OneProps): Region => p.ctx.regions.find((r) => r.id === p.at.region)!;
const path = (p: OneProps, more = ''): string => `/v1/payouts/${encodeURIComponent(p.at.id)}${more}`;

const get = (p: OneProps): Command<OneMsg> =>
  call(regionAt(p), p.ctx.token, 'GET', path(p), {
    schema: Payout,
    onSuccess: (payout): OneMsg => ({ _tag: 'Got', payout }),
    onFailure: (reason, status): OneMsg => ({ _tag: 'GetFailed', reason, status }),
    key: 'payout',
  });

const change = (p: OneProps, more: string): Command<OneMsg> =>
  call(regionAt(p), p.ctx.token, 'POST', path(p, more), {
    body: {},
    schema: Payout,
    onSuccess: (payout): OneMsg => ({ _tag: 'Changed', payout }),
    onFailure: (reason, status): OneMsg => ({ _tag: 'ChangeFailed', reason, status }),
    key: 'change',
  });

const without = (r: Readonly<Record<string, boolean>>, owner: string): Readonly<Record<string, boolean>> => {
  const { [owner]: _, ...rest } = r;
  return rest;
};

export const PoolPayout = define<OneState, OneMsg, OneProps, PageOut>()('pool-payout', {
  shadow: false,
  props: { ...pageProps, at: prop.value(At, { required: true }) },
  init: (p) => [{ payout: asking([regionAt(p)]), pending: {}, confirming: false, busy: false, error: undefined }, [get(p)]],
  intent: {
    Decide: ({ target, checked }) => {
      const owner = target.getAttribute('data-owner');
      return owner === null || checked === undefined ? undefined : { _tag: 'Decide', owner, included: checked };
    },
    StartApprove: true,
    CancelApprove: true,
    Approve: true,
    Retry: true,
  },
  update: {
    Got: (s, m, { props: p }) => ({ ...s, payout: answered(s.payout, p.at.region, m.payout) }),
    GetFailed: (s, m, { props: p }) => [{ ...s, payout: failed(s.payout, p.at.region, m.reason) }, unauthorized(m.status)],
    Decide: (s, m, { props: p }) => {
      if (s.pending[m.owner] !== undefined) {
        return s;
      }
      return [
        { ...s, pending: { ...s.pending, [m.owner]: m.included }, error: undefined },
        [
          call(regionAt(p), p.ctx.token, 'PUT', path(p, `/lines/${encodeURIComponent(m.owner)}`), {
            body: { included: m.included },
            schema: Payout,
            onSuccess: (payout): OneMsg => ({ _tag: 'Decided', owner: m.owner, payout }),
            onFailure: (reason, status): OneMsg => ({ _tag: 'DecideFailed', owner: m.owner, reason, status }),
            key: `line:${m.owner}`,
          }),
        ],
      ];
    },
    Decided: (s, m, { props: p }) => ({ ...s, pending: without(s.pending, m.owner), payout: answered(s.payout, p.at.region, m.payout) }),
    // The tick goes back to what the pool holds, which is read again.
    DecideFailed: (s, m, { props: p }) => [{ ...s, pending: without(s.pending, m.owner), error: m.reason }, [get(p), ...unauthorized(m.status)]],
    StartApprove: (s) => ({ ...s, confirming: true, error: undefined }),
    CancelApprove: (s) => ({ ...s, confirming: false }),
    Approve: (s, _m, { props: p }) => (s.busy ? s : [{ ...s, busy: true, error: undefined }, [change(p, '/approve')]]),
    Retry: (s, _m, { props: p }) => (s.busy ? s : [{ ...s, busy: true, error: undefined }, [change(p, '/retry')]]),
    Changed: (s, m, { props: p }) => ({ ...s, busy: false, confirming: false, payout: answered(s.payout, p.at.region, m.payout) }),
    ChangeFailed: (s, m, { props: p }) => [{ ...s, busy: false, confirming: false, error: m.reason }, [get(p), ...unauthorized(m.status)]],
  },
  view: (s, _i, { props }) => payoutView(s, props),
});

