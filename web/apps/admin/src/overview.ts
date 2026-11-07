// The overview: for each region, whether its pool answers, and what waits
// for the operator there: applications and requests for servers to decide,
// payouts to approve, and the payout wallet's state.
import { define, html, type Command, type TemplateResult } from '@gyral/core';
import { ApplicationList, PayoutList, PayoutWallet, ServerRequestList, type Payout } from '@lfm/contracts';
import { pages } from './routes.ts';
import {
  answered, asking, call, emitPage, eth, failed, pageProps, regionNote, unauthorized, type Answer, type Answers, type Ctx,
  type PageOut, type PageProps, type Region,
} from '@lfm/regions';

type Got =
  | { readonly q: 'health'; readonly value: true }
  | { readonly q: 'applications'; readonly value: number }
  | { readonly q: 'requests'; readonly value: number }
  | { readonly q: 'payouts'; readonly value: readonly Payout[] }
  | { readonly q: 'wallet'; readonly value: PayoutWallet };

type Question = Got['q'];

export type State = { readonly [Q in Question]: Answers<Extract<Got, { q: Q }>['value']> };

export type Msg =
  | { readonly _tag: 'Refresh' }
  | ({ readonly _tag: 'Got'; readonly region: string } & Got)
  | { readonly _tag: 'Failed'; readonly q: Question; readonly region: string; readonly reason: string; readonly status: number };

function ask(ctx: Ctx): Command<Msg>[] {
  return ctx.regions.flatMap((r) => {
    const got = (g: Got): Msg => ({ _tag: 'Got', region: r.id, ...g });
    const fail = (q: Question) => (reason: string, status: number): Msg => ({ _tag: 'Failed', q, region: r.id, reason, status });
    const key = (q: Question) => `${q}:${r.id}`;
    return [
      call<unknown, Msg>(r, undefined, 'GET', '/healthz', { onSuccess: () => got({ q: 'health', value: true }), onFailure: fail('health'), key: key('health') }),
      call(r, ctx.token, 'GET', '/v1/applications?status=pending', {
        schema: ApplicationList, onSuccess: (l) => got({ q: 'applications', value: l.applications.length }), onFailure: fail('applications'),
        key: key('applications'),
      }),
      call(r, ctx.token, 'GET', '/v1/server-requests?status=pending', {
        schema: ServerRequestList, onSuccess: (l) => got({ q: 'requests', value: l.requests.length }), onFailure: fail('requests'),
        key: key('requests'),
      }),
      call(r, ctx.token, 'GET', '/v1/payouts', {
        schema: PayoutList, onSuccess: (l) => got({ q: 'payouts', value: l.payouts }), onFailure: fail('payouts'), key: key('payouts'),
      }),
      call(r, ctx.token, 'GET', '/v1/payout-wallet', {
        schema: PayoutWallet, onSuccess: (w) => got({ q: 'wallet', value: w }), onFailure: fail('wallet'), key: key('wallet'),
      }),
    ];
  });
}

const fresh = (ctx: Ctx): State => {
  const none = asking(ctx.regions);
  return { health: none, applications: none, requests: none, payouts: none, wallet: none };
};

export const PoolOverview = define<State, Msg, PageProps, PageOut>()('pool-overview', {
  shadow: false,
  props: pageProps,
  init: (props) => [fresh(props.ctx), ask(props.ctx)],
  intent: { Refresh: true },
  update: {
    Refresh: (_s, _m, { props }) => [fresh(props.ctx), ask(props.ctx)],
    Got: (s, m) => ({ ...s, [m.q]: answered(s[m.q] as Answers<unknown>, m.region, m.value) }),
    Failed: (s, m) => [{ ...s, [m.q]: failed(s[m.q] as Answers<unknown>, m.region, m.reason) }, unauthorized(m.status)],
  },
  view: (s, i, { props }) => {
    const { regions } = props.ctx;
    const all = [s.health, s.applications, s.requests, s.payouts, s.wallet] as const;
    return html`
      <h1>Overview</h1>
      ${regionNote(regions, ...all)}
      <div class="regions">
        ${regions.filter((r) => all.some((a) => a[r.id]?._tag !== 'Failed')).map((r) => region(r, s))}
      </div>
      <p><button type="button" data-intent=${i.Refresh}>Ask again</button></p>
    `;
  },
});

/** What a region says, line by line; a line it has not answered yet says so. */
function line<T>(a: Answer<T> | undefined, say: (value: T) => TemplateResult | string): TemplateResult | string {
  switch (a?._tag) {
    case 'Answered':
      return say(a.value);
    case 'Failed':
      return html`<span class="error">${a.reason}</span>`;
    default:
      return html`<span class="muted">Asking…</span>`;
  }
}

const count = (n: number, one: string, many: string): string => (n === 0 ? `No ${many}` : `${String(n)} ${n === 1 ? one : many}`);

function region(r: Region, s: State): TemplateResult {
  return html`<section aria-labelledby=${`region-${r.id}`}>
    <h2 id=${`region-${r.id}`}>${r.name}</h2>
    <ul class="facts">
      <li>${line(s.health[r.id], () => 'The pool is reachable.')}</li>
      <li>${line(s.applications[r.id], (n) => html`<a href=${pages.href('applications', {})}>${count(n, 'application', 'applications')} to decide</a>`)}</li>
      <li>${line(s.requests[r.id], (n) => html`<a href=${pages.href('requests', {})}>${count(n, 'request for a server', 'requests for servers')} to decide</a>`)}</li>
      ${payoutLines(r, s.payouts[r.id])}
      <li>${line(s.wallet[r.id], (w) =>
        !w.configured
          ? 'Payout wallet: not configured.'
          : html`Payout wallet <code>${w.address}</code>: ${w.problem !== '' ? html`<span class="error">${w.problem}</span>` : `holds ${eth(w.balance_wei)}`}; approved payouts owe ${eth(w.owed_wei)}.`,
      )}</li>
    </ul>
  </section>`;
}

/** A line for each payout waiting for approval, linked to it. */
function payoutLines(r: Region, a: Answer<readonly Payout[]> | undefined): TemplateResult {
  if (a?._tag !== 'Answered') {
    return html`<li>${line(a, () => '')}</li>`;
  }
  const waiting = a.value.filter((p) => p.status === 'waiting');
  if (waiting.length === 0) {
    return html`<li>No payout waits for your approval.</li>`;
  }
  return html`${waiting.map((p) => {
    const monday = p.window_start.slice(0, 10);
    return html`<li>
      <a href=${`${pages.href('payout', { monday })}?region=${r.id}`}>Payout for the week of ${monday}</a> to approve: ${eth(p.paying_wei)}
    </li>`;
  })}`;
}
