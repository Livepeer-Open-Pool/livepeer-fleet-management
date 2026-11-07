// The audit log: every region's record of what operators changed, and who,
// newest first, a page at a time; each region pages on its own.
import { define, html, intentsOf, nothing, type Command, type TemplateResult } from '@gyral/core';
import { AuditPage, type AuditEntry } from '@lfm/contracts';
import {
  answered, asking, call, failed, pageProps, regionNote, regionSections, unauthorized, when, type Answers, type Ctx, type PageOut,
  type PageProps, type Region,
} from './regions.ts';
import { alert } from './decide.ts';

const PAGE = 100;

/** A region's entries so far, and where its next older page starts (0 for none). */
interface Log {
  readonly entries: readonly AuditEntry[];
  readonly before: number;
}

export interface State {
  readonly logs: Answers<Log>;
  readonly more: Readonly<Record<string, boolean>>; // an older page on its way, by region
  readonly errors: Readonly<Record<string, string>>;
}

export type Msg =
  | { readonly _tag: 'Paged'; readonly region: string; readonly page: AuditPage; readonly older: boolean }
  | { readonly _tag: 'PageFailed'; readonly region: string; readonly older: boolean; readonly reason: string; readonly status: number }
  | { readonly _tag: 'Older'; readonly region: string };

const page = (ctx: Ctx, r: Region, before: number): Command<Msg> =>
  call(r, ctx.token, 'GET', `/v1/audit?limit=${String(PAGE)}${before > 0 ? `&before=${String(before)}` : ''}`, {
    schema: AuditPage,
    onSuccess: (p): Msg => ({ _tag: 'Paged', region: r.id, page: p, older: before > 0 }),
    onFailure: (reason, status): Msg => ({ _tag: 'PageFailed', region: r.id, older: before > 0, reason, status }),
    key: `audit:${r.id}`,
  });

export const PoolAudit = define<State, Msg, PageProps, PageOut>()('pool-audit', {
  shadow: false,
  props: pageProps,
  init: (p) => [{ logs: asking(p.ctx.regions), more: {}, errors: {} }, p.ctx.regions.map((r) => page(p.ctx, r, 0))],
  intent: {
    Older: ({ target }) => {
      const region = target.getAttribute('data-region');
      return region === null ? undefined : { _tag: 'Older', region };
    },
  },
  update: {
    Paged: (s, m) => {
      const a = s.logs[m.region];
      const before = m.older && a?._tag === 'Answered' ? a.value.entries : [];
      const { [m.region]: _, ...more } = s.more;
      return { ...s, more, logs: answered(s.logs, m.region, { entries: [...before, ...m.page.entries], before: m.page.next_before }) };
    },
    PageFailed: (s, m) => {
      const { [m.region]: _, ...more } = s.more;
      // An older page that failed leaves what was shown; a first page that failed names the region.
      return [
        m.older ? { ...s, more, errors: { ...s.errors, [m.region]: m.reason } } : { ...s, more, logs: failed(s.logs, m.region, m.reason) },
        unauthorized(m.status),
      ];
    },
    Older: (s, m, { props }) => {
      const a = s.logs[m.region];
      const r = props.ctx.regions.find((x) => x.id === m.region);
      if (r === undefined || a?._tag !== 'Answered' || a.value.before === 0 || s.more[m.region] === true) {
        return s;
      }
      const { [m.region]: _, ...errors } = s.errors;
      return [{ ...s, errors, more: { ...s.more, [m.region]: true } }, [page(props.ctx, r, a.value.before)]];
    },
  },
  view: (s, _i, { props }) => html`
    <h1>Audit</h1>
    <p class="muted">What operators changed in each region, and who: a session’s email address, or api token for the pool’s API token.</p>
    ${regionNote(props.ctx.regions, s.logs)}
    ${regionSections(props.ctx.regions, s.logs, (r, log) => table(r, log, s.more[r.id] === true, s.errors[r.id]))}
  `,
});

const i = intentsOf<typeof PoolAudit>();

function table(r: Region, log: Log, busy: boolean, error: string | undefined): TemplateResult {
  if (log.entries.length === 0) {
    return html`<p class="muted">Nothing has been changed in ${r.name} yet.</p>`;
  }
  return html`
    <div class="scroll"><table>
      <thead><tr><th scope="col">When</th><th scope="col">Who</th><th scope="col">What</th><th scope="col">To</th><th scope="col">Detail</th></tr></thead>
      <tbody>
        ${log.entries.map(
          (e) => html`<tr>
            <td>${when(e.at)}</td>
            <td>${e.actor}</td>
            <th scope="row"><code>${e.action}</code></th>
            <td><code>${e.subject}</code></td>
            <td>${e.detail}</td>
          </tr>`,
        )}
      </tbody>
    </table></div>
    ${log.before === 0
      ? nothing
      : html`<button type="button" data-intent=${i.Older} data-region=${r.id} aria-busy=${busy} ?disabled=${busy}>Older entries</button>`}
    ${alert(error)}
  `;
}
