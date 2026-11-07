// The server requests page's view: a pure function of its state, naming intents.
import { each, html, intentsOf, nothing, type TemplateResult } from '@gyral/core';
import type { Deployment, ServerRequest } from '@lfm/contracts';
import { asker, regionsOf, type PoolRequests, type Props, type State } from './requests.ts';
import { alert, cardKey, choices, declared, reasonDialog } from './decide.ts';
import { regionNote, regionSections, valueIn, when, type Region } from './regions.ts';

const i = intentsOf<typeof PoolRequests>();

export function view(s: State, _i: unknown, { props }: { readonly props: Props }): TemplateResult {
  const regions = regionsOf(props);
  return html`
    <h1>${props.only === undefined ? 'Requests for servers' : 'Request for a server'}</h1>
    <p class="muted">Members ask for another server here; their first ones come with their applications.</p>
    ${s.notice === undefined ? nothing : html`<p role="status" class="notice">${s.notice}</p>`}
    ${regionNote(regions, s.lists)}
    ${regionSections(regions, s.lists, (r, requests) =>
      requests.length === 0
        ? html`<p class="muted">${props.only === undefined ? 'No requests for servers wait for you.' : `${r.name} has no request with this id.`}</p>`
        : html`${each(requests, (x) => x.id, card, (x) => picked(s, r, x))}`,
    )}
  `;
}

interface Picked {
  readonly region: Region;
  readonly asker: string;
  readonly deployments: readonly Deployment[] | undefined;
  readonly chosen: readonly string[];
  readonly busy: boolean;
  readonly error: string | undefined;
  readonly declining: string | undefined;
}

function picked(s: State, r: Region, x: ServerRequest): Picked {
  const key = cardKey(r.id, x.id);
  return {
    region: r,
    asker: asker(s, r.id, x.member_id),
    deployments: valueIn(s.deployments, r.id),
    chosen: s.chosen[key]?.[0] ?? [],
    busy: s.busy[key] === true,
    error: s.errors[key],
    declining: s.declining?.key === key ? s.declining.reason : undefined,
  };
}

function card(x: ServerRequest, p: Picked): TemplateResult {
  const key = cardKey(p.region.id, x.id);
  return html`<article aria-labelledby=${`request-${key}`}>
    <h3 id=${`request-${key}`}>${x.server.label}</h3>
    <p>${p.asker} asks to add it.</p>
    <p>${declared(x.server)}</p>
    <dl>
      <dt>Asked</dt>
      <dd>${when(x.created_at)}</dd>
      <dt>Status</dt>
      <dd>${x.status}${x.decided_at === '' ? '' : `, ${when(x.decided_at)}`}</dd>
      ${x.server_id === '' ? nothing : html`<dt>Server</dt><dd><code>${x.server_id}</code></dd>`}
      ${x.reason === '' ? nothing : html`<dt>Reason</dt><dd>${x.reason}</dd>`}
    </dl>
    ${x.status === 'pending'
      ? html`
          ${choices(i.Choose, key, 0, x.server, p.deployments, p.chosen, p.busy)}
          <div class="buttons">
            <button type="button" data-intent=${i.Approve} data-key=${key} aria-busy=${p.busy} ?disabled=${p.busy}>Approve ${x.server.label}</button>
            <button type="button" class="danger" data-intent=${i.StartDecline} data-key=${key} ?disabled=${p.busy}>Decline</button>
          </div>
          ${alert(p.error)}
          ${p.declining === undefined
            ? nothing
            : reasonDialog(`Decline ${x.server.label}`, p.declining, p.busy, { edited: i.ReasonEdited, confirm: i.Decline, cancel: i.CancelDecline }, 'Decline request')}
        `
      : nothing}
  </article>`;
}
