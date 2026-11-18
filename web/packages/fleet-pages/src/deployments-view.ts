// The deployments page's view: a pure function of its state, naming intents.
import { each, html, intentsOf, nothing, type TemplateResult } from '@gyral/core';
import type { Deployment, Rollout } from '@lfm/contracts';
import type { Editing, FleetDeployments, State, TestEditor } from './deployments.ts';
import { place, summary } from './rollouts.ts';

const i = intentsOf<typeof FleetDeployments>();

type Maybe = TemplateResult | typeof nothing;

const alert = (error: string | undefined): Maybe => (error === undefined ? nothing : html`<p role="alert">${error}</p>`);

const unit = (mode: Deployment['mode']): string => (mode === 'persistent' ? 'hour' : 'request');

export function view(s: State): TemplateResult {
  return html`
    ${s.notice === undefined ? nothing : html`<p role="status" class="notice">${s.notice}</p>`}
    ${deployments(s)}
    ${s.editing === undefined ? nothing : editor(s.editing)}
  `;
}

function deployments(s: State): TemplateResult {
  return html`
    <section aria-labelledby="deployments">
      <h2 id="deployments">Deployments</h2>
      <div class="buttons">
        <button type="button" data-intent=${i.New}>New deployment</button>
        <button type="button" data-intent=${i.Refresh}>Refresh</button>
      </div>
      ${alert(s.listError)}
      ${s.rolloutError === undefined ? nothing : html`<p role="alert">Rollouts: ${s.rolloutError}</p>`}
      ${
        s.deployments === undefined
          ? html`<p role="status">Loading deployments…</p>`
          : s.deployments.length === 0
            ? html`<p>No deployments yet.</p>`
            : html`<table>
                <thead>
                  <tr>
                    <th scope="col">Deployment</th>
                    <th scope="col">Capability</th>
                    <th scope="col">Serves</th>
                    <th scope="col">Price</th>
                    <th scope="col">Image</th>
                    <th scope="col">Rollout</th>
                    <th scope="col"><span class="visually-hidden">Actions</span></th>
                  </tr>
                </thead>
                <tbody>
                  ${each(s.deployments, (d) => d.id, row, (d) => s.rollouts?.find((r) => r.deployment_id === d.id))}
                </tbody>
              </table>`
      }
    </section>
  `;
}

// A row reads only its deployment and its rollout.
function row(d: Deployment, r: Rollout | undefined): TemplateResult {
  const [name = d.image, digest = ''] = d.image.split('@sha256:');
  return html`
    <tr>
      <th scope="row">${d.id}</th>
      <td>${d.capability}</td>
      <td>${d.capacity} ${d.mode === 'persistent' ? 'session' : 'request'}${d.capacity === 1 ? '' : 's'} at once</td>
      <td class="price">$${d.price_usd} per ${d.price_unit}</td>
      <td><code title=${d.image}>${name}@${digest.slice(0, 12)}…</code></td>
      <td class="rollout">${r === undefined ? nothing : rollout(r)}</td>
      <td class="actions">
        <form class="action" data-intent=${i.Edit}>
          <input type="hidden" name="id" value=${d.id} />
          <button type="submit">Edit</button>
        </form>
      </td>
    </tr>
  `;
}

/** How far a deployment's instances have got, and where each that is not done is. */
function rollout(r: Rollout): TemplateResult {
  const rest = r.instances.filter((in_) => in_.state !== 'done');
  return html`
    <span class="summary">${summary(r)}</span>
    ${rest.length === 0
      ? nothing
      : html`<ul class="instances">
          ${rest.map((in_) => html`<li><span class="deployment">${in_.server_id}</span> <span class=${`state state-${in_.state}`}>${place(in_)}</span></li>`)}
        </ul>`}
  `;
}

function editor(e: Editing): TemplateResult {
  const f = e.form;
  return html`
    <section aria-labelledby="editor" class="editor">
      <h2 id="editor">${e.id === undefined ? 'New deployment' : `Edit ${e.id}`}</h2>
      <form data-intent=${i.Save}>
        <fieldset ?disabled=${e.busy}>
          <legend>On the node</legend>
          <label>
            Name
            <input name="id" required ?readonly=${e.id !== undefined} pattern="[a-z0-9][a-z0-9_\\-]{0,62}"
              value=${f.id} data-intent=${i.Edited} />
          </label>
          <label>
            Capability
            <input name="capability" required value=${f.capability} data-intent=${i.Edited} />
          </label>
          <label>
            Serves
            <select name="mode" data-intent=${i.Edited}>
              <option value="single-shot" ?selected=${f.mode === 'single-shot'}>Single requests</option>
              <option value="persistent" ?selected=${f.mode === 'persistent'}>Sessions</option>
            </select>
          </label>
          <label>
            At once, on one server
            <input name="capacity" type="number" min="1" max="10000" required value=${f.capacity} data-intent=${i.Edited} />
          </label>
          <label>
            Price, in US dollars per ${unit(f.mode)}
            <input name="price_usd" inputmode="decimal" required pattern="(0|[1-9][0-9]*)(\\.[0-9]{1,18})?"
              value=${f.price_usd} data-intent=${i.Edited} />
          </label>
          <label>
            Session events path
            <input name="events_path" placeholder="none" value=${f.events_path} data-intent=${i.Edited} />
          </label>
          <label class="wide">
            Envelope
            <input name="envelope" placeholder="none" maxlength="1024" pattern="\\{.*\\}" spellcheck="false"
              aria-describedby="envelope-hint" value=${f.envelope} data-intent=${i.Edited} />
            <small id="envelope-hint">The live runner standard’s envelope, as compact JSON of at most 1,024 bytes.
              Gateways find the deployment by it; the node shows it unchanged.</small>
          </label>
        </fieldset>
        <fieldset ?disabled=${e.busy}>
          <legend>Container</legend>
          <label class="wide">
            Image, pinned by digest
            <input name="image" required placeholder="registry.example.com/app@sha256:…" value=${f.image} data-intent=${i.Edited} />
          </label>
          ${lines('command', 'Command', 'One argument a line; none runs the image’s own command.', f.command, e.fixed.command !== undefined)}
          ${lines('env', 'Environment', 'One NAME=value a line.', f.env, e.fixed.env !== undefined)}
          <label>
            Port
            <input name="port" type="number" min="1" max="65535" required value=${f.port} data-intent=${i.Edited} />
          </label>
          <label>
            GPUs
            <input name="gpus" required placeholder="all, none or a number" value=${f.gpus} data-intent=${i.Edited} />
          </label>
          <label>
            Shared memory
            <input name="shm_size" placeholder="Docker’s default" value=${f.shm_size} data-intent=${i.Edited} />
          </label>
          <label>
            Model cache path
            <input name="cache_path" placeholder="none" value=${f.cache_path} data-intent=${i.Edited} />
          </label>
        </fieldset>
        <div class="buttons">
          <button type="submit" aria-busy=${e.busy} ?disabled=${e.busy}>Save</button>
          <button type="button" data-intent=${i.Close}>Close</button>
        </div>
      </form>
      ${alert(e.error)}
      ${e.id === undefined ? nothing : remove(e.id, e)}
      ${e.test === undefined ? nothing : test(e.test)}
    </section>
  `;
}

/** A field of one entry a line, or a note when the deployment's entries do not fit lines. */
function lines(name: 'command' | 'env', label: string, hint: string, value: string, fixed: boolean): TemplateResult {
  if (fixed) {
    return html`<p class="wide">
      ${label}: kept as it is. It has an empty entry, or one over several lines, which a line cannot show; change it with
      <code>fleet deployment put</code>.
    </p>`;
  }
  return html`
    <div class="wide field">
      <label>
        ${label}
        <textarea name=${name} rows="3" spellcheck="false" aria-describedby=${`${name}-hint`} data-intent=${i.Edited}>${value}</textarea>
      </label>
      <small id=${`${name}-hint`}>${hint}</small>
    </div>
  `;
}

function remove(id: string, e: Editing): TemplateResult {
  return html`
    <div class="buttons">
      ${
        e.confirmDelete
          ? html`<p>Delete ${id} for good? Servers assigned it must be given others first.</p>
              <button type="button" class="danger" data-intent=${i.Delete} ?disabled=${e.busy}>Delete ${id}</button>
              <button type="button" data-intent=${i.KeepIt}>Keep it</button>`
          : html`<button type="button" data-intent=${i.AskDelete}>Delete…</button>`
      }
    </div>
  `;
}

function test(t: TestEditor): TemplateResult {
  return html`
    <section aria-labelledby="test">
      <h3 id="test">Its test</h3>
      <p>
        The request every server of this deployment is sent, and what a good answer looks like: the document
        <code>fleet deployment test put</code> takes. A server whose answers fail it is taken out of rotation.
        ${t.loaded && !t.exists ? html`<strong>It has none yet; this example is a place to start.</strong>` : nothing}
      </p>
      ${
        t.loaded
          ? html`<form data-intent=${i.SaveTest}>
              <label class="wide">
                Test, as JSON
                <textarea name="test" rows="16" spellcheck="false" data-intent=${i.TestEdited}>${t.text}</textarea>
              </label>
              <div class="buttons">
                <button type="submit" aria-busy=${t.busy} ?disabled=${t.busy}>Save test</button>
                ${
                  t.exists
                    ? html`<button type="button" data-intent=${i.RemoveTest} ?disabled=${t.busy}>Remove test</button>`
                    : nothing
                }
              </div>
            </form>`
          : html`<p role="status">Loading its test…</p>`
      }
      ${alert(t.error)}
    </section>
  `;
}
