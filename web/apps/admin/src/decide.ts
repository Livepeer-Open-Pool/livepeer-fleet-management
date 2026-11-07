// What deciding a pending application or request for a server shares: the
// choice of deployments each server runs, a reason to turn it down, and the
// card each is shown on.
import { html, nothing, type IntentInput, type TemplateResult } from '@gyral/core';
import type { DeclaredServer, Deployment } from '@lfm/contracts';

/** A card's key: its region and the id of what it shows. */
export const cardKey = (region: string, id: string): string => `${region}/${id}`;

/** A deployment ticked or unticked for one server of a card. */
export interface Choice {
  readonly key: string;
  readonly server: number;
  readonly deployment: string;
  readonly checked: boolean;
}

/** Reads a deployment's checkbox: its card, server and deployment are its data attributes. */
export function parseChoice({ target, checked }: IntentInput): Choice | undefined {
  const key = target.getAttribute('data-key');
  const server = Number(target.getAttribute('data-server'));
  const deployment = target.getAttribute('data-deployment');
  if (key === null || deployment === null || !Number.isInteger(server) || server < 0 || checked === undefined) {
    return undefined;
  }
  return { key, server, deployment, checked };
}

/** The choices with this one made. */
export function toggle(
  chosen: Readonly<Record<string, readonly (readonly string[])[]>>,
  c: Choice,
): Readonly<Record<string, readonly (readonly string[])[]>> {
  const servers = [...(chosen[c.key] ?? [])];
  while (servers.length <= c.server) {
    servers.push([]);
  }
  const now = servers[c.server]!.filter((d) => d !== c.deployment);
  servers[c.server] = c.checked ? [...now, c.deployment] : now;
  return { ...chosen, [c.key]: servers };
}

/** How many GPUs a server declared. */
const gpusOf = (server: DeclaredServer): number => server.gpus.reduce((n, g) => n + g.count, 0);

/** How many GPUs a deployment asks for; 0 when it asks for none or all of them. */
const gpusWanted = (d: Deployment): number => (/^[0-9]+$/.test(d.gpus) ? Number(d.gpus) : 0);

/** A server as its owner declared it: label: 2 × NVIDIA RTX 4090, … */
export const declared = (server: DeclaredServer): string =>
  `${server.label}: ${server.gpus.map((g) => `${String(g.count)} × ${g.model}`).join(', ')}`;

/**
 * The deployments a server may run, as checkboxes bound to the choice. One
 * that asks for more GPUs than the server declared cannot be chosen.
 */
export function choices(
  choose: string,
  key: string,
  n: number,
  server: DeclaredServer,
  deployments: readonly Deployment[] | undefined,
  chosen: readonly string[],
  disabled: boolean,
): TemplateResult {
  if (deployments === undefined) {
    return html`<p class="muted">Finding this region’s deployments…</p>`;
  }
  if (deployments.length === 0) {
    return html`<p class="muted">This region’s fleet control has no deployments yet, so the server would run nothing.</p>`;
  }
  return html`<fieldset>
    <legend>${server.label} runs</legend>
    ${deployments.map((d) => {
      const tooBig = gpusWanted(d) > gpusOf(server);
      return html`<label class="check">
        <input type="checkbox" data-intent=${choose} data-key=${key} data-server=${String(n)} data-deployment=${d.id}
          ?checked=${chosen.includes(d.id)} ?disabled=${disabled || tooBig} />
        ${d.id} <small>${d.capability}${tooBig ? `, needs ${d.gpus} GPUs` : ''}</small>
      </label>`;
    })}
  </fieldset>`;
}

/** The dialog that asks why something is turned down. */
export function reasonDialog(
  title: string,
  reason: string,
  busy: boolean,
  intents: { readonly edited: string; readonly confirm: string; readonly cancel: string },
  action: string,
): TemplateResult {
  return html`<dialog open aria-labelledby="reason-title">
    <h3 id="reason-title">${title}</h3>
    <form data-intent=${intents.confirm}>
      <label>
        Reason
        <textarea name="reason" rows="3" required maxlength="500" data-intent=${intents.edited}>${reason}</textarea>
      </label>
      <p class="muted">Whoever asked reads this reason.</p>
      <div class="buttons">
        <button type="submit" class="danger" aria-busy=${busy} ?disabled=${busy}>${action}</button>
        <button type="button" data-intent=${intents.cancel}>Cancel</button>
      </div>
    </form>
  </dialog>`;
}

export const alert = (error: string | undefined): TemplateResult | typeof nothing =>
  error === undefined ? nothing : html`<p role="alert">${error}</p>`;
