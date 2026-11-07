// What the console shows: a pure function of its state, naming intents.
import { each, html, intentsOf, nothing, type TemplateResult } from '@gyral/core';
import type { Instance, Server } from '@lfm/contracts';
import type { FleetConsole, State } from './console.ts';

const i = intentsOf<typeof FleetConsole>();

export function view(s: State): TemplateResult {
  const signedIn = s.token !== undefined && s.api !== undefined;
  return html`
    <header>
      <h1>Fleet console</h1>
      ${signedIn ? html`<button type="button" data-intent=${i.SignOut}>Sign out</button>` : nothing}
    </header>
    <main>${body(s)}</main>
  `;
}

function body(s: State): TemplateResult {
  if (s.configError !== undefined) {
    return html`<p role="alert">${s.configError}</p>`;
  }
  if (s.api === undefined) {
    return html`<p role="status">Finding fleet control…</p>`;
  }
  if (s.token === undefined) {
    return signIn(s);
  }
  return html`${issued(s)}${servers(s)}${addServer(s)}`;
}

function signIn(s: State): TemplateResult {
  return html`
    <section aria-labelledby="sign-in">
      <h2 id="sign-in">Sign in</h2>
      <p>Use the operator's API token. The console keeps it in this browser until you sign out.</p>
      <form data-intent=${i.SignIn}>
        <label>
          API token
          <input type="password" name="token" autocomplete="off" required
            value=${s.signIn.token} data-intent=${i.TokenEdited} />
        </label>
        <button type="submit" aria-busy=${s.signIn.busy} ?disabled=${s.signIn.busy}>Sign in</button>
      </form>
      ${s.signIn.error === undefined ? nothing : html`<p role="alert">${s.signIn.error}</p>`}
    </section>
  `;
}

function issued(s: State): TemplateResult | typeof nothing {
  if (s.issued === undefined) {
    return nothing;
  }
  return html`
    <section class="issued" role="alert" aria-labelledby="issued">
      <h2 id="issued">The credential of ${s.issued.server.id}</h2>
      <p>This is shown once. Put it in the file the server's agent names as <code>credential_file</code>.</p>
      <p><code class="secret">${s.issued.credential}</code></p>
      <button type="button" data-intent=${i.Dismiss}>Done</button>
    </section>
  `;
}

function servers(s: State): TemplateResult {
  return html`
    <section aria-labelledby="servers">
      <h2 id="servers">Servers</h2>
      <button type="button" data-intent=${i.Refresh}>Refresh</button>
      ${s.listError === undefined ? nothing : html`<p role="alert">${s.listError}</p>`}
      ${
        s.servers === undefined
          ? html`<p role="status">Loading servers…</p>`
          : s.servers.length === 0
            ? html`<p>No servers yet. Add one below.</p>`
            : html`<table>
                <thead>
                  <tr>
                    <th scope="col">Server</th>
                    <th scope="col">Owner</th>
                    <th scope="col">Relay</th>
                    <th scope="col">Sessions</th>
                    <th scope="col">Instances</th>
                    <th scope="col"><span class="visually-hidden">Actions</span></th>
                  </tr>
                </thead>
                <tbody>
                  ${each(s.servers, (srv) => srv.id, row, (srv) => ({
                    busy: s.busy[srv.id] === true,
                    error: s.rowError[srv.id],
                  }))}
                </tbody>
              </table>`
      }
    </section>
  `;
}

interface RowState {
  readonly busy: boolean;
  readonly error: string | undefined;
}

// A row reads only its server and its picked state; each action is a form of its own.
function row(srv: Server, r: RowState): TemplateResult {
  return html`
    <tr aria-busy=${r.busy}>
      <th scope="row">
        ${srv.id}${srv.retiring ? html` <span class="badge">retiring</span>` : nothing}
        ${r.error === undefined ? nothing : html`<p role="alert" class="error">${r.error}</p>`}
      </th>
      <td>${srv.owner_id}</td>
      <td>${srv.relay_id === '' ? html`<span class="muted">not connected</span>` : srv.relay_id}</td>
      <td>${srv.sessions}</td>
      <td><ul class="instances">${srv.instances.map((inst) => instance(srv.id, inst, r.busy))}</ul></td>
      <td class="actions">
        ${action(srv.id, '', 'credential', 'New credential', r.busy)}
        ${srv.retiring ? nothing : action(srv.id, '', 'retire', 'Retire', r.busy)}
      </td>
    </tr>
  `;
}

function instance(server: string, inst: Instance, busy: boolean): TemplateResult {
  const state = inst.rotation + (inst.hold ? ', held' : '') + (inst.moving ? ', moving' : '');
  return html`
    <li>
      <span class="deployment">${inst.deployment_id}</span>
      <span class=${`rotation rotation-${inst.rotation}`} title=${inst.reason}>${state}</span>
      ${
        inst.hold
          ? action(server, inst.deployment_id, 'release', 'Release', busy)
          : html`${action(server, inst.deployment_id, 'in', 'Hold in', busy)}
              ${action(server, inst.deployment_id, 'out', 'Hold out', busy)}`
      }
    </li>
  `;
}

function action(server: string, deployment: string, what: string, label: string, busy: boolean): TemplateResult {
  return html`
    <form class="action" data-intent=${i.Act}>
      <input type="hidden" name="server" value=${server} />
      <input type="hidden" name="deployment" value=${deployment} />
      <button type="submit" name="action" value=${what} ?disabled=${busy}>${label}</button>
    </form>
  `;
}

function addServer(s: State): TemplateResult {
  return html`
    <section aria-labelledby="add-server">
      <h2 id="add-server">Add a server</h2>
      <form data-intent=${i.Add}>
        <label>
          Name
          <input name="id" required pattern="[a-z0-9][a-z0-9_\\-]{0,62}" value=${s.add.id} data-intent=${i.AddEdited} />
        </label>
        <label>
          Owner
          <input name="owner" required value=${s.add.owner} data-intent=${i.AddEdited} />
        </label>
        <label>
          Deployments
          <input name="deployments" placeholder="chat, live" value=${s.add.deployments} data-intent=${i.AddEdited} />
        </label>
        <button type="submit" aria-busy=${s.add.busy} ?disabled=${s.add.busy}>Add server</button>
      </form>
      ${s.add.error === undefined ? nothing : html`<p role="alert">${s.add.error}</p>`}
    </section>
  `;
}
