// The usage page's view: a pure function of its state, naming intents.
import { each, html, intentsOf, nothing, type TemplateResult } from '@gyral/core';
import type { UsageSummary, UsageSummaryRow } from '@lfm/contracts';
import { csv, csvName, duration, totals, type FleetUsage, type Query, type State, type Total } from './usage.ts';

const i = intentsOf<typeof FleetUsage>();

const keyName = (group: Query['group']): string => (group === 'server' ? 'Server' : 'Deployment');

export function view(s: State): TemplateResult {
  return html`
    <section aria-labelledby="usage" aria-busy=${s.busy}>
      <h2 id="usage">Usage</h2>
      ${s.query === undefined ? html`<p role="status">Reading the clock…</p>` : controls(s.query)}
      ${s.error === undefined ? nothing : html`<p role="alert">${s.error}</p>`}
      ${
        s.summary === undefined
          ? s.busy
            ? html`<p role="status">Loading usage…</p>`
            : nothing
          : summary(s.summary)
      }
    </section>
  `;
}

function controls(q: Query): TemplateResult {
  return html`
    <form class="controls" data-intent=${i.Refresh}>
      <label>
        By
        <select name="group" data-intent=${i.Changed}>
          <option value="deployment" ?selected=${q.group === 'deployment'}>Deployment</option>
          <option value="server" ?selected=${q.group === 'server'}>Server</option>
        </select>
      </label>
      <label>
        Each
        <select name="period" data-intent=${i.Changed}>
          <option value="day" ?selected=${q.period === 'day'}>Day</option>
          <option value="hour" ?selected=${q.period === 'hour'}>Hour</option>
        </select>
      </label>
      <label>
        From
        <input type="date" name="from" required value=${q.from} data-intent=${i.Changed} />
      </label>
      <label>
        To
        <input type="date" name="to" required value=${q.to} data-intent=${i.Changed} />
      </label>
      <button type="submit">Refresh</button>
    </form>
    <p class="hint">Days and hours are UTC. Usage counts in the hour or day it ended in.</p>
  `;
}

function summary(s: UsageSummary): TemplateResult {
  if (s.rows.length === 0) {
    return html`<p>Nothing was served in this range.</p>`;
  }
  const key = keyName(s.group);
  return html`
    <table>
      <caption>Over the range</caption>
      <thead>
        <tr>
          <th scope="col">${key}</th>
          ${measures()}
        </tr>
      </thead>
      <tbody>
        ${each(totals(s.rows), (t) => t.key, total)}
      </tbody>
    </table>
    <table>
      <caption>By ${s.period}</caption>
      <thead>
        <tr>
          <th scope="col">${s.period === 'hour' ? 'Hour' : 'Day'}</th>
          <th scope="col">${key}</th>
          ${measures()}
        </tr>
      </thead>
      <tbody>
        ${each(s.rows, (r) => `${r.starts_at} ${r.key}`, period, () => s.period)}
      </tbody>
    </table>
    <p>
      <a href=${`data:text/csv;charset=utf-8,${encodeURIComponent(csv(s))}`} download=${csvName(s)}>Download these rows as CSV</a>
    </p>
  `;
}

function measures(): TemplateResult {
  return html`
    <th scope="col" class="number">Earned, US dollars</th>
    <th scope="col" class="number">Sessions</th>
    <th scope="col" class="number">Session time</th>
    <th scope="col" class="number">Requests</th>
  `;
}

function cells(t: Total): TemplateResult {
  return html`
    <td class="number">${t.value_usd}</td>
    <td class="number">${t.sessions}</td>
    <td class="number">${duration(t.session_ms)}</td>
    <td class="number">${t.requests}</td>
  `;
}

// Rows read only their arguments.
function total(t: Total): TemplateResult {
  return html`<tr><th scope="row">${t.key}</th>${cells(t)}</tr>`;
}

function period(r: UsageSummaryRow, each: Query['period']): TemplateResult {
  // starts_at is UTC: the day, or the day and the hour.
  const at = each === 'day' ? r.starts_at.slice(0, 10) : `${r.starts_at.slice(0, 10)} ${r.starts_at.slice(11, 16)}`;
  return html`<tr><td><time datetime=${r.starts_at}>${at}</time></td><th scope="row">${r.key}</th>${cells(r)}</tr>`;
}
