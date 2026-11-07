// A member's earnings in each region, week by week: what their servers
// served at the operator's prices, what the week's batch pays them once it
// closes, and where that payment stands, with its transaction once paid.
import { define, html, type TemplateResult } from '@gyral/core';
import { MemberWeekList, type MemberWeek } from '@lfm/contracts';
import { answered, asking, call, eth, failed, regionNote, regionSections, type Answers, type Region } from '@lfm/regions';
import { pageProps, type PageOut, type PageProps } from './ctx.ts';
import { unauthorized } from './session.ts';
import { usd } from '@lfm/regions';

export interface State {
  /** Each region's weeks; null where the wallet is not a member, or is banned. */
  readonly weeks: Answers<readonly MemberWeek[] | null>;
}

export type Msg =
  | { readonly _tag: 'Weeks'; readonly region: string; readonly weeks: readonly MemberWeek[] | null }
  | { readonly _tag: 'Failed'; readonly region: string; readonly reason: string; readonly status: number };

export const MemberEarnings = define<State, Msg, PageProps, PageOut>()('member-earnings', {
  shadow: false,
  props: pageProps,
  init: (p) => [
    { weeks: asking(p.ctx.regions) },
    p.ctx.regions.map((r) =>
      call(r, p.ctx.token, 'GET', '/v1/me/earnings', {
        schema: MemberWeekList,
        onSuccess: (l): Msg => ({ _tag: 'Weeks', region: r.id, weeks: l.weeks }),
        onFailure: (reason, status): Msg => (status === 403 ? { _tag: 'Weeks', region: r.id, weeks: null } : { _tag: 'Failed', region: r.id, reason, status }),
        key: `earnings:${r.id}`,
      }),
    ),
  ],
  intent: {},
  update: {
    Weeks: (s, m) => ({ weeks: answered(s.weeks, m.region, m.weeks) }),
    Failed: (s, m) => [{ weeks: failed(s.weeks, m.region, m.reason) }, unauthorized(m.status)],
  },
  view: (s, _i, { props }) => html`
    <h1>Your earnings</h1>
    <p class="muted">Each week runs from Monday, 00:00 UTC. When it closes, what the pool’s node earned that week is shared by what each member’s servers served, less the operator’s commission; the operator then approves the week’s payout, and the pool pays it to the address you signed in with.</p>
    ${regionNote(props.ctx.regions, s.weeks)}
    ${regionSections(props.ctx.regions, s.weeks, (r, weeks) => table(r, weeks))}
  `,
});

/** Where a week's payment stands. */
function standing(w: MemberWeek): TemplateResult | string {
  if (w.closed_at === '') {
    return 'open: served so far';
  }
  if (w.line === 'excluded') {
    return `left out of the payout${w.reason === '' ? '' : `: ${w.reason}`}`;
  }
  switch (w.payment) {
    case 'none':
      return w.line === 'none' ? 'closed; the payout is being made' : 'waiting for the operator’s approval';
    case 'to_pay':
      return 'approved, to be paid';
    case 'sending':
      return 'approved, being sent';
    case 'paid':
      return html`paid in <code class="badge">${w.tx_hash}</code>`;
    case 'failed':
      return 'approved, but the payment failed; the operator puts it back in line';
  }
}

function table(r: Region, weeks: readonly MemberWeek[] | null): TemplateResult {
  if (weeks === null) {
    return html`<p>You are not a member in ${r.name}. Your overview says where you stand.</p>`;
  }
  if (weeks.length === 0) {
    return html`<p class="muted">Your servers have served nothing in ${r.name} yet.</p>`;
  }
  return html`<div class="scroll"><table>
    <caption>Your weeks in ${r.name}</caption>
    <thead><tr><th scope="col">Week of</th><th scope="col" class="number">Served</th><th scope="col" class="number">Your share</th><th scope="col">Payment</th></tr></thead>
    <tbody>
      ${weeks.map(
        (w) => html`<tr>
          <th scope="row">${w.window_start.slice(0, 10)}</th>
          <td class="number">${usd(w.usage_usd)}</td>
          <td class="number">${w.payment_wei === '' ? '' : eth(w.payment_wei)}</td>
          <td>${standing(w)}</td>
        </tr>`,
      )}
    </tbody>
  </table></div>`;
}
