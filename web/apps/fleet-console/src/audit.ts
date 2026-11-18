// The audit page: every change an operator made through fleet control, newest
// first: who, when, what and to what. Fleet control writes each entry with
// the change it records, so the page shows nothing that did not happen.
import { define, each, html, nothing, type Command, type TemplateResult } from '@gyral/core';
import { AuditPage, type AuditEntry } from '@lfm/contracts';
import { call, emitPage, pageProps, type PageOut, type PageProps, type Session } from '@lfm/fleet-pages';

/** How many entries a page asks for at a time. */
const pageSize = 50;

export interface State {
  readonly entries: readonly AuditEntry[] | undefined; // undefined until loaded
  /** Where the older entries start; 0 when there are none. */
  readonly next: number;
  readonly busy: boolean;
  readonly error: string | undefined;
}

export type Msg =
  | { readonly _tag: 'Refresh' }
  | { readonly _tag: 'Older' }
  | { readonly _tag: 'Listed'; readonly entries: readonly AuditEntry[]; readonly next: number; readonly older: boolean }
  | { readonly _tag: 'ListFailed'; readonly reason: string; readonly status: number };

/** The newest entries, or those older than before. */
const page = (session: Session, before: number): Command<Msg> =>
  call<AuditPage, Msg>(session, 'GET', `/v1/audit?limit=${String(pageSize)}${before === 0 ? '' : `&before=${String(before)}`}`, {
    schema: AuditPage,
    onSuccess: (p) => ({ _tag: 'Listed', entries: p.entries, next: p.next_before, older: before !== 0 }),
    onFailure: (reason, status) => ({ _tag: 'ListFailed', reason, status }),
    key: 'audit',
  });

export const FleetAudit = define<State, Msg, PageProps, PageOut>()('fleet-audit', {
  shadow: false,
  props: pageProps,
  init: (props) => [{ entries: undefined, next: 0, busy: true, error: undefined }, [page(props.session, 0)]],
  intent: { Refresh: true, Older: true },
  update: {
    Refresh: (s, _m, { props }) => [{ ...s, busy: true, error: undefined }, [page(props.session, 0)]],
    Older: (s, _m, { props }) => (s.busy || s.next === 0 ? s : [{ ...s, busy: true, error: undefined }, [page(props.session, s.next)]]),
    Listed: (s, m) => ({ entries: m.older ? [...(s.entries ?? []), ...m.entries] : m.entries, next: m.next, busy: false, error: undefined }),
    ListFailed: (s, m) => [{ ...s, busy: false, error: m.reason }, m.status === 401 ? [emitPage({ _tag: 'Unauthorized' })] : []],
  },
  view: (s, i) => html`
    <section aria-labelledby="audit">
      <h2 id="audit">Who changed what</h2>
      <p>Every change made through fleet control, newest first. The pool acts as the owner: its own audit log names the person.</p>
      <button type="button" data-intent=${i.Refresh}>Refresh</button>
      ${s.error === undefined ? nothing : html`<p role="alert">${s.error}</p>`}
      ${s.entries === undefined
        ? s.error === undefined
          ? html`<p role="status">Loading changes…</p>`
          : nothing
        : s.entries.length === 0
          ? html`<p>Nothing has been changed yet.</p>`
          : html`<table>
              <thead>
                <tr>
                  <th scope="col">When (UTC)</th>
                  <th scope="col">Who</th>
                  <th scope="col">What</th>
                  <th scope="col">To</th>
                  <th scope="col">Detail</th>
                </tr>
              </thead>
              <tbody>
                ${each(s.entries, (e) => String(e.seq), row)}
              </tbody>
            </table>`}
      ${s.next === 0 ? nothing : html`<button type="button" data-intent=${i.Older} aria-busy=${s.busy} ?disabled=${s.busy}>Older changes</button>`}
    </section>
  `,
});

// A row reads only its entry.
function row(e: AuditEntry): TemplateResult {
  return html`
    <tr>
      <td><time datetime=${e.at}>${e.at.slice(0, 10)} ${e.at.slice(11, 19)}</time></td>
      <td>${e.actor}</td>
      <td><code>${e.action}</code></td>
      <th scope="row">${e.subject}</th>
      <td>${e.detail}</td>
    </tr>
  `;
}
