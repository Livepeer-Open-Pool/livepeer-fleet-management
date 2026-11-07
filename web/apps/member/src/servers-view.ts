// The servers page's view: a pure function of its state, naming intents.
import { html, intentsOf, nothing, type TemplateResult } from '@gyral/core';
import type { Instance, MemberServerState, ServerRequest, TestResult } from '@lfm/contracts';
import { regionNote, regionSections, valueIn, when, type Region } from '@lfm/regions';
import type { PageProps } from './ctx.ts';
import { serverKey, type Ask, type MemberServers, type State } from './servers.ts';

const i = intentsOf<typeof MemberServers>();

export function view(s: State, _i: unknown, { props }: { readonly props: PageProps }): TemplateResult {
  const { regions } = props.ctx;
  return html`
    <h1>Your servers</h1>
    ${s.issued === undefined ? nothing : issued(s.issued.label, s.issued.credential.credential, s.issued.credential.agent_command)}
    ${regionNote(regions, s.servers, s.requests)}
    ${regionSections(regions, s.servers, (r, servers) =>
      servers === null
        ? html`<p>You are not a member in ${r.name}: ${s.notMember[r.id] ?? ''}. Your overview says where you stand.</p>`
        : html`
            ${servers.length === 0 ? html`<p class="muted">You have no servers in ${r.name}.</p>` : servers.map((x) => card(r, x, s))}
            ${asked(valueIn(s.requests, r.id) ?? [])}
            ${ask(r, s.asks[r.id])}
          `,
    )}
  `;
}

function issued(label: string, credential: string, command: string): TemplateResult {
  return html`<section aria-labelledby="issued" class="issued">
    <h2 id="issued">The credential for ${label}</h2>
    <p><strong>This is shown once.</strong> The server’s fleet agent presents it to the pool’s relays; its old credential no longer works.</p>
    <p><code class="secret">${credential}</code></p>
    ${command === ''
      ? html`<p>The operator has not named the fleet agent’s image yet: ask them how to start it with this credential.</p>`
      : html`<p>Start the fleet agent on the server with this command. It runs as root, since it starts your apps with Docker.</p>
          <pre><code class="command">${command}</code></pre>`}
    <p><button type="button" data-intent=${i.Saved}>I have saved it</button></p>
  </section>`;
}

const rotation: Record<Instance['rotation'], string> = { in: 'in rotation', probation: 'on probation', out: 'out of rotation' };

function card(r: Region, x: MemberServerState, s: State): TemplateResult {
  const key = serverKey(r.id, x.server.id);
  const busy = s.busy[key] === true;
  const results = s.tests[key];
  return html`<article aria-labelledby=${`server-${key}`}>
    <h3 id=${`server-${key}`}>${x.server.label}</h3>
    <p>${x.server.gpus.map((g) => `${String(g.count)} × ${g.model}`).join(', ')} <code class="badge">${x.server.id}</code></p>
    <p>
      ${x.server.registration === 'retired'
        ? 'Removed: it finishes its sessions, then leaves the fleet.'
        : x.server.registration === 'registered'
        ? x.connected
          ? `Connected, serving ${x.sessions === 1 ? '1 session' : `${String(x.sessions)} sessions`}.`
          : 'Not connected. Start its fleet agent with a new credential.'
        : x.server.registration === 'registering'
          ? 'The pool is registering it with its fleet; this takes up to a minute.'
          : html`<span class="error">The fleet refused it: ${x.server.problem}</span>`}
      ${x.retiring ? ' It is being retired: it finishes its sessions, then leaves the fleet.' : ''}
    </p>
    ${x.instances.length === 0
      ? html`<p class="muted">It runs nothing yet.</p>`
      : html`<div class="scroll"><table>
          <caption>What it runs</caption>
          <thead><tr><th scope="col">Deployment</th><th scope="col">Rotation</th><th scope="col">Why</th></tr></thead>
          <tbody>
            ${x.instances.map(
              (n) => html`<tr>
                <th scope="row">${n.deployment_id}</th>
                <td>${n.leaving ? 'leaving this server once its sessions finish' : `${rotation[n.rotation]}${n.hold ? ', held by the operator' : ''}`}</td>
                <td>${n.reason}</td>
              </tr>`,
            )}
          </tbody>
        </table></div>`}
    ${tests(results)}
    ${x.server.registration === 'retired'
      ? nothing
      : html`<div class="buttons">
          ${x.server.registration === 'registered'
            ? html`<button type="button" data-intent=${i.StartReplace} data-key=${key} aria-busy=${busy} ?disabled=${busy}>Take a new credential</button>`
            : nothing}
          <button type="button" class="danger" data-intent=${i.StartRemove} data-key=${key} ?disabled=${busy}>Remove this server</button>
        </div>`}
    ${s.errors[key] === undefined ? nothing : html`<p role="alert">${s.errors[key]}</p>`}
    ${s.confirming === key ? confirm(x.server.label, busy) : nothing}
    ${s.removing === key ? remove(x.server.label, busy) : nothing}
  </article>`;
}

function tests(results: readonly TestResult[] | string | undefined): TemplateResult {
  if (results === undefined) {
    return html`<p class="muted">Reading its tests…</p>`;
  }
  if (typeof results === 'string') {
    return html`<p class="error">Its tests could not be read: ${results}</p>`;
  }
  if (results.length === 0) {
    return html`<p class="muted">No tests yet: relays test it once it is connected.</p>`;
  }
  return html`<div class="scroll"><table>
    <caption>Recent tests</caption>
    <thead><tr><th scope="col">When</th><th scope="col">Deployment</th><th scope="col">Result</th><th scope="col" class="number">Took</th></tr></thead>
    <tbody>
      ${results.slice(0, 10).map(
        (t) => html`<tr>
          <td>${when(t.at)}</td>
          <th scope="row">${t.deployment_id}</th>
          <td>${t.ok ? 'passed' : html`<span class="error">failed: ${t.detail}</span>`}</td>
          <td class="number">${t.latency_ms} ms</td>
        </tr>`,
      )}
    </tbody>
  </table></div>`;
}

function confirm(label: string, busy: boolean): TemplateResult {
  return html`<dialog open aria-labelledby="replace-title">
    <h3 id="replace-title">Replace the credential of ${label}?</h3>
    <p>Its current credential stops working at once, and the server disconnects until its fleet agent starts with the new one.</p>
    <div class="buttons">
      <button type="button" class="danger" data-intent=${i.Replace} aria-busy=${busy} ?disabled=${busy}>Replace the credential</button>
      <button type="button" data-intent=${i.CancelReplace}>Cancel</button>
    </div>
  </dialog>`;
}

const status = (x: ServerRequest): string =>
  x.status === 'pending' ? 'waiting for the operator' : x.status === 'approved' ? 'approved: it is in your servers above' : `declined: ${x.reason}`;

function asked(requests: readonly ServerRequest[]): TemplateResult | typeof nothing {
  if (requests.length === 0) {
    return nothing;
  }
  return html`<div class="scroll"><table>
    <caption>Servers you asked for</caption>
    <thead><tr><th scope="col">Server</th><th scope="col">GPUs</th><th scope="col">Status</th><th scope="col">Asked</th></tr></thead>
    <tbody>
      ${requests.map(
        (x) => html`<tr>
          <th scope="row">${x.server.label}</th>
          <td>${x.server.gpus.map((g) => `${String(g.count)} × ${g.model}`).join(', ')}</td>
          <td>${status(x)}</td>
          <td>${when(x.created_at)}</td>
        </tr>`,
      )}
    </tbody>
  </table></div>`;
}

function ask(r: Region, a: Ask | undefined): TemplateResult | typeof nothing {
  if (a === undefined) {
    return nothing;
  }
  return html`<form aria-label=${`Ask for another server in ${r.name}`} data-intent=${i.Ask} data-region=${r.id} class="ask">
    <h3>Ask for another server</h3>
    <label>Name for this server
      <input name="label" required maxlength="40" value=${a.label} data-region=${r.id} data-intent=${i.AskEdited} />
    </label>
    <label>GPU model
      <input name="model" required maxlength="64" value=${a.model} data-region=${r.id} data-intent=${i.AskEdited} />
    </label>
    <label>How many
      <input name="count" type="number" required min="1" max="16" step="1" value=${a.count} data-region=${r.id} data-intent=${i.AskEdited} />
    </label>
    <button type="submit" aria-busy=${a.busy} ?disabled=${a.busy}>Ask for this server</button>
    ${a.error === undefined ? nothing : html`<p role="alert">${a.error}</p>`}
  </form>`;
}

function remove(label: string, busy: boolean): TemplateResult {
  return html`<dialog open aria-labelledby="remove-title">
    <h3 id="remove-title">Remove ${label} from the pool?</h3>
    <p>It finishes its sessions, then leaves the fleet. Its credential stops working, and you cannot bring it back: to serve with it again, ask for a server.</p>
    <div class="buttons">
      <button type="button" class="danger" data-intent=${i.Remove} aria-busy=${busy} ?disabled=${busy}>Remove the server</button>
      <button type="button" data-intent=${i.CancelRemove}>Cancel</button>
    </div>
  </dialog>`;
}
