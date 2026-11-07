// The payouts pages' views: pure functions of their state, naming intents.
import { html, intentsOf, nothing, type TemplateResult } from '@gyral/core';
import type { Payout, PayoutLine, PayoutWallet } from '@lfm/contracts';
import { pages } from './routes.ts';
import { alert } from './decide.ts';
import { eth, regionNote, when, type Answer, type Region } from '@lfm/regions';
import { regionAt, type OneProps, type OneState, type PoolPayout } from './payouts.ts';

const i = intentsOf<typeof PoolPayout>();

const statusText: Record<Payout['status'], string> = {
  waiting: 'waiting for your approval',
  approved: 'approved, being paid',
  paid: 'paid',
  empty: 'paid no member',
};

const mondayOf = (p: Payout): string => p.window_start.slice(0, 10);

/** A region's weeks, newest first, and its payout wallet. */
export function weeks(r: Region, payouts: readonly Payout[], wallet: Answer<PayoutWallet> | undefined): TemplateResult {
  return html`
    <p>${walletLine(r, wallet)}</p>
    ${payouts.length === 0
      ? html`<p class="muted">No week has closed yet.</p>`
      : html`<div class="scroll"><table>
          <thead><tr><th scope="col">Week of</th><th scope="col">Status</th><th scope="col" class="number">Pays</th><th scope="col" class="number">Members</th></tr></thead>
          <tbody>
            ${payouts.map(
              (p) => html`<tr>
                <th scope="row"><a href=${`${pages.href('payout', { monday: mondayOf(p) })}?region=${r.id}`}>${mondayOf(p)}</a></th>
                <td>${statusText[p.status]}${p.problem === '' ? '' : html` <span class="error">${p.problem}</span>`}</td>
                <td class="number">${eth(p.paying_wei)}</td>
                <td class="number">${p.lines.filter((l) => l.state === 'included').length} of ${p.lines.length}</td>
              </tr>`,
            )}
          </tbody>
        </table></div>`}
  `;
}

function walletLine(r: Region, a: Answer<PayoutWallet> | undefined): TemplateResult | string {
  if (a?._tag !== 'Answered') {
    return a?._tag === 'Failed' ? html`<span class="error">${a.reason}</span>` : html`<span class="muted">Asking about the payout wallet…</span>`;
  }
  const w = a.value;
  if (!w.configured) {
    return `Payout wallet: not configured. ${r.name} cannot send approved payouts until its pool names one.`;
  }
  return html`Payout wallet <code>${w.address}</code> on chain ${w.chain_id}:
    ${w.problem === '' ? `holds ${eth(w.balance_wei)}` : html`<span class="error">${w.problem}</span>`};
    approved payouts owe ${eth(w.owed_wei)}.`;
}

/** One week's payout. */
export function payoutView(s: OneState, props: OneProps): TemplateResult {
  const r = regionAt(props);
  const a = s.payout[r.id];
  return html`
    <p><a href=${pages.href('payouts', {})}>All payouts</a></p>
    <h1>The week of ${props.at.id} in ${r.name}</h1>
    ${regionNote([r], s.payout)}
    ${a?._tag === 'Answered' ? payout(r, a.value, s) : a?._tag === 'Asking' ? html`<p class="muted">Asking ${r.name}…</p>` : nothing}
  `;
}

function payout(r: Region, p: Payout, s: OneState): TemplateResult {
  const included = p.lines.filter((l) => l.state === 'included');
  const members = included.length === 1 ? '1 member' : `${String(included.length)} members`;
  const waiting = p.status === 'waiting';
  return html`
    <p>
      ${waiting ? 'Waiting for your approval.' : p.approved_at === '' ? statusText[p.status] : `Approved ${when(p.approved_at)} by ${p.approved_by}.`}
      ${p.paid_at === '' ? '' : ` Paid ${when(p.paid_at)}.`}
    </p>
    ${p.problem === '' ? nothing : html`<p class="error">${p.problem}</p>`}
    <p>${included.length === 0 ? `Pays no one: ${eth(p.paying_wei)}.` : `Pays ${members}: ${eth(p.paying_wei)}.`}
      <span class="muted">The week’s batch pays ${eth(p.payable_wei)} to every owner, the operator included.</span></p>
    <div class="scroll"><table>
      <thead><tr><th scope="col">Member</th><th scope="col">Address</th><th scope="col" class="number">Amount</th><th scope="col">Pay</th><th scope="col">Payment</th></tr></thead>
      <tbody>${p.lines.map((l) => line(l, waiting, s.pending[l.owner_id]))}</tbody>
    </table></div>
    ${alert(s.error)}
    <div class="buttons">
      ${waiting && included.length > 0
        ? html`<button type="button" data-intent=${i.StartApprove} ?disabled=${s.busy}>Approve this payout</button>`
        : nothing}
      ${p.lines.some((l) => l.payment === 'failed')
        ? html`<button type="button" data-intent=${i.Retry} aria-busy=${s.busy} ?disabled=${s.busy}>Put failed payments back in line</button>`
        : nothing}
    </div>
    ${s.confirming ? confirm(r, included.length, p.paying_wei, s.busy) : nothing}
  `;
}

const paymentText: Record<PayoutLine['payment'], string> = {
  none: '',
  to_pay: 'to pay',
  sending: 'sending',
  paid: 'paid',
  failed: 'failed',
};

function line(l: PayoutLine, waiting: boolean, pending: boolean | undefined): TemplateResult {
  const name = l.display_name === '' ? l.owner_id : l.display_name;
  const included = pending ?? l.state === 'included';
  return html`<tr>
    <th scope="row">${name}</th>
    <td>${l.address === '' ? html`<span class="muted">no member</span>` : html`<code>${l.address}</code>`}</td>
    <td class="number">${eth(l.amount_wei)}</td>
    <td>
      <label class="check">
        <input type="checkbox" aria-label=${`Pay ${name}`} data-intent=${i.Decide} data-owner=${l.owner_id}
          ?checked=${included} ?disabled=${!waiting || pending !== undefined} />
        ${l.state === 'included' ? 'paid with the payout' : `left out${l.reason === '' ? '' : `: ${l.reason}`}`}
      </label>
    </td>
    <td>
      ${paymentText[l.payment]}
      ${l.tx_hash === '' ? nothing : html`<code class="badge">${l.tx_hash}</code>`}
      ${l.problem === '' ? nothing : html`<span class="error">${l.problem}</span>`}
    </td>
  </tr>`;
}

function confirm(r: Region, count: number, wei: string, busy: boolean): TemplateResult {
  return html`<dialog open aria-labelledby="approve-title">
    <h3 id="approve-title">Approve this payout</h3>
    <p>${count === 1 ? '1 payment' : `${String(count)} payments`}, ${eth(wei)} in all, from ${r.name}’s payout wallet.</p>
    <p class="muted">Approval fixes every line; each payment is then sent once.</p>
    <div class="buttons">
      <button type="button" data-intent=${i.Approve} aria-busy=${busy} ?disabled=${busy}>Approve and pay</button>
      <button type="button" data-intent=${i.CancelApprove}>Cancel</button>
    </div>
  </dialog>`;
}
