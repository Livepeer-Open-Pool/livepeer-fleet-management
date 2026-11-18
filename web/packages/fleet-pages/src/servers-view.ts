// The servers page's view: a pure function of its state, naming intents.
import { each, html, intentsOf, nothing, type TemplateResult } from '@gyral/core';
import type { Agent, Instance, Server, TestResult } from '@lfm/contracts';
import type { FleetServers, State, Tests } from './servers.ts';

const i = intentsOf<typeof FleetServers>();

export function view(s: State): TemplateResult {
  return html`${issued(s)}${servers(s)}${s.tests === undefined ? nothing : tests(s.tests)}${addServer(s)}`;
}

function issued(s: State): TemplateResult | typeof nothing {
  if (s.issued === undefined) {
    return nothing;
  }
  return html`
    <section class="issued" role="alert" aria-labelledby="issued">
      <h2 id="issued">The credential of ${s.issued.server.id}</h2>
      ${s.issued.agent_command === ''
        ? html`<p>This is shown once. Put it in the file the server's agent names as <code>credential_file</code>.</p>`
        : html`<p>This is shown once. Run this on the server to start its fleet agent with it:</p>
            <pre><code class="command">${s.issued.agent_command}</code></pre>
            <p>The credential alone:</p>`}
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
      ${s.agentsError === undefined ? nothing : html`<p role="alert">Agents: ${s.agentsError}</p>`}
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
                    <th scope="col">Agent</th>
                    <th scope="col">Instances</th>
                    <th scope="col"><span class="visually-hidden">Actions</span></th>
                  </tr>
                </thead>
                <tbody>
                  ${each(s.servers, (srv) => srv.id, row, (srv) => ({
                    busy: s.busy[srv.id] === true,
                    error: s.rowError[srv.id],
                    agent: s.agents?.of[srv.id],
                    wanted: s.agents?.wanted ?? '',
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
  readonly agent: Agent | undefined;
  readonly wanted: string;
}

/** An image as people name a release: its tag, or the start of its digest. */
function short(image: string): string {
  const digest = /@(sha256:[0-9a-f]{12})/.exec(image);
  if (digest?.[1] !== undefined) {
    return `${digest[1]}…`;
  }
  const tag = /:([^/:]+)$/.exec(image);
  return tag?.[1] ?? image;
}

/** A server's agent: the image it runs, and how far it is from the one fleet control wants. */
export function agentLabel(a: Agent | undefined, wanted: string): string {
  if (a === undefined) {
    return '';
  }
  switch (a.state) {
    case 'not_connected':
      return 'not connected';
    case 'unknown':
      return 'does not say';
    case 'current':
      return short(a.image);
    case 'behind':
      return `${short(a.image)}, behind ${short(wanted)}`;
    case 'draining':
      return `${short(a.image)}, finishing its sessions to move to ${short(wanted)}`;
    case 'upgrading':
      return `${short(a.image)}, moving to ${short(wanted)}`;
  }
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
      <td class=${`agent agent-${r.agent?.state ?? 'none'}`} title=${r.agent?.image ?? ''}>${agentLabel(r.agent, r.wanted)}</td>
      <td><ul class="instances">${srv.instances.map((inst) => instance(srv.id, inst, r.busy))}</ul></td>
      <td class="actions">
        ${srv.retiring ? nothing : runs(srv, r.busy)}
        <button type="button" value=${srv.id} data-intent=${i.ShowTests}>Tests</button>
        ${action(srv.id, '', 'credential', 'New credential', r.busy)}
        ${srv.retiring ? nothing : action(srv.id, '', 'retire', 'Retire', r.busy)}
      </td>
    </tr>
  `;
}

function instance(server: string, inst: Instance, busy: boolean): TemplateResult {
  const state = inst.rotation + (inst.hold ? ', held' : '') + (inst.moving ? ', moving' : '') + (inst.leaving ? ', leaving' : '');
  return html`
    <li>
      <span class="deployment">${inst.deployment_id}</span>
      <span class=${`rotation rotation-${inst.rotation}`} title=${inst.reason}>${state}</span>
      ${inst.capacity === 0 ? nothing : html`<span class="cap">takes ${inst.capacity}</span>`}
      ${
        inst.leaving
          ? nothing
          : inst.hold
          ? action(server, inst.deployment_id, 'release', 'Release', busy)
          : html`${action(server, inst.deployment_id, 'in', 'Hold in', busy)}
              ${action(server, inst.deployment_id, 'out', 'Hold out', busy)}`
      }
      ${inst.leaving ? nothing : cap(server, inst, busy)}
    </li>
  `;
}

/** What the server runs, as deployment ids separated by commas, which the operator replaces. */
function runs(srv: Server, busy: boolean): TemplateResult {
  return html`
    <form class="action runs" data-intent=${i.Act}>
      <input type="hidden" name="server" value=${srv.id} />
      <input type="hidden" name="deployment" value="" />
      <input name="deployments" aria-label=${`What ${srv.id} runs`} placeholder="chat, live" value=${srv.deployments.join(', ')} />
      <button type="submit" name="action" value="deployments" ?disabled=${busy}>Change what it runs</button>
    </form>
  `;
}

/** The most sessions an instance takes; blank for its deployment's capacity. */
function cap(server: string, inst: Instance, busy: boolean): TemplateResult {
  return html`
    <form class="action cap" data-intent=${i.Act}>
      <input type="hidden" name="server" value=${server} />
      <input type="hidden" name="deployment" value=${inst.deployment_id} />
      <input type="number" name="capacity" min="0" max="10000" placeholder="its deployment’s"
        aria-label=${`Sessions ${server}’s ${inst.deployment_id} takes`} value=${inst.capacity === 0 ? '' : String(inst.capacity)} />
      <button type="submit" name="action" value="capacity" ?disabled=${busy}>Cap</button>
    </form>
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

/** A server's latest test results, newest first, as fleet control lists them. */
function tests(t: Tests): TemplateResult {
  return html`
    <section class="tests" aria-labelledby="tests">
      <h2 id="tests">Tests of ${t.server}</h2>
      <button type="button" data-intent=${i.HideTests}>Close</button>
      ${t.error === undefined ? nothing : html`<p role="alert">${t.error}</p>`}
      ${
        t.results === undefined
          ? t.error === undefined
            ? html`<p role="status">Loading tests…</p>`
            : nothing
          : t.results.length === 0
            ? html`<p>No relay has tested ${t.server} in the last two weeks.</p>`
            : html`<table>
                <thead>
                  <tr>
                    <th scope="col">When (UTC)</th>
                    <th scope="col">Deployment</th>
                    <th scope="col">Outcome</th>
                    <th scope="col">Answered in</th>
                    <th scope="col">What was wrong</th>
                  </tr>
                </thead>
                <tbody>
                  ${each(t.results, (r) => r.id, testRow)}
                </tbody>
              </table>`
      }
    </section>
  `;
}

function testRow(r: TestResult): TemplateResult {
  return html`
    <tr>
      <td><time datetime=${r.at}>${r.at.slice(0, 10)} ${r.at.slice(11, 19)}</time></td>
      <td>${r.deployment_id}</td>
      <td class=${r.ok ? 'passed' : 'failed'}>${r.ok ? 'passed' : 'failed'}</td>
      <td>${r.latency_ms} ms</td>
      <td>${r.detail}</td>
    </tr>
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
