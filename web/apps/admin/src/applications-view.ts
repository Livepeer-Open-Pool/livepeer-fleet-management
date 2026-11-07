// The applications page's view: a pure function of its state, naming intents.
import { each, html, intentsOf, nothing, type TemplateResult } from '@gyral/core';
import type { Application, Deployment } from '@lfm/contracts';
import type { PoolApplications, Props, State } from './applications.ts';
import { alert, cardKey, choices, declared, reasonDialog } from './decide.ts';
import { regionNote, regionSections, valueIn, when, type Region } from './regions.ts';

const i = intentsOf<typeof PoolApplications>();

export function view(s: State, _i: unknown, { props }: { readonly props: Props }): TemplateResult {
  const regions = props.only === undefined ? props.ctx.regions : props.ctx.regions.filter((r) => r.id === props.only?.region);
  return html`
    <h1>${props.only === undefined ? 'Applications' : 'Application'}</h1>
    ${props.only === undefined
      ? html`<label>
          Show
          <select data-intent=${i.Show}>
            ${(['pending', 'approved', 'rejected', 'all'] as const).map(
              (v) => html`<option value=${v} ?selected=${s.show === v}>${v === 'pending' ? 'waiting for you' : v}</option>`,
            )}
          </select>
        </label>`
      : nothing}
    ${s.notice === undefined ? nothing : html`<p role="status" class="notice">${s.notice}</p>`}
    ${regionNote(regions, s.lists)}
    ${regionSections(regions, s.lists, (r, apps) =>
      apps.length === 0
        ? html`<p class="muted">No applications ${s.show === 'all' ? 'yet' : s.show === 'pending' ? 'wait for you' : `are ${s.show}`}.</p>`
        : html`${each(apps, (a) => a.id, card, (a) => picked(s, r, a))}`,
    )}
  `;
}

interface Picked {
  readonly region: Region;
  readonly deployments: readonly Deployment[] | undefined;
  readonly chosen: readonly (readonly string[])[];
  readonly busy: boolean;
  readonly error: string | undefined;
  readonly rejecting: string | undefined; // the reason being written, when this card is being turned down
}

function picked(s: State, r: Region, a: Application): Picked {
  const key = cardKey(r.id, a.id);
  return {
    region: r,
    deployments: valueIn(s.deployments, r.id),
    chosen: s.chosen[key] ?? [],
    busy: s.busy[key] === true,
    error: s.errors[key],
    rejecting: s.rejecting?.key === key ? s.rejecting.reason : undefined,
  };
}

function card(a: Application, p: Picked): TemplateResult {
  const key = cardKey(p.region.id, a.id);
  const terms = a.terms.map((t) => `${t.scope} terms, version ${String(t.version)}`).join('; ');
  return html`<article aria-labelledby=${`app-${key}`}>
    <h3 id=${`app-${key}`}>${a.display_name}</h3>
    <dl>
      <dt>Wallet</dt>
      <dd><code>${a.address}</code></dd>
      <dt>Applied</dt>
      <dd>${when(a.created_at)}</dd>
      <dt>Signed</dt>
      <dd>${terms}</dd>
      <dt>Status</dt>
      <dd>${a.status}${a.decided_at === '' ? '' : `, ${when(a.decided_at)}`}</dd>
      ${a.reason === '' ? nothing : html`<dt>Reason</dt><dd>${a.reason}</dd>`}
    </dl>
    <ul>
      ${a.servers.map((server) => html`<li>${declared(server)}</li>`)}
    </ul>
    ${a.status === 'pending' ? decide(key, a, p) : nothing}
  </article>`;
}

function decide(key: string, a: Application, p: Picked): TemplateResult {
  return html`
    ${a.servers.map((server, n) => choices(i.Choose, key, n, server, p.deployments, p.chosen[n] ?? [], p.busy))}
    <div class="buttons">
      <button type="button" data-intent=${i.Approve} data-key=${key} aria-busy=${p.busy} ?disabled=${p.busy}>Approve ${a.display_name}</button>
      <button type="button" class="danger" data-intent=${i.StartReject} data-key=${key} ?disabled=${p.busy}>Reject</button>
    </div>
    ${alert(p.error)}
    ${p.rejecting === undefined
      ? nothing
      : reasonDialog(`Reject ${a.display_name}’s application`, p.rejecting, p.busy, { edited: i.ReasonEdited, confirm: i.Reject, cancel: i.CancelReject }, 'Reject application')}
  `;
}
