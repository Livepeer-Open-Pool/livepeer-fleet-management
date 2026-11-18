// The operators page: who operates the fleet with a token of their own. The
// owner, who signs in with the token in fleet control's config, adds one,
// seeing their token once, and removes one, asking first. A named operator
// sees the list.
import { define, each, html, intentsOf, nothing, type Command, type TemplateResult } from '@gyral/core';
import { OperatorAccountList, OperatorToken, SignedIn, type OperatorAccount } from '@lfm/contracts';
import { call, emitPage, pageProps, type PageOut, type PageProps, type Session } from '@lfm/fleet-pages';

export interface State {
  /** Whose token the session carries; undefined until fleet control says. */
  readonly me: SignedIn | undefined;
  readonly operators: readonly OperatorAccount[] | undefined; // undefined until loaded
  readonly listError: string | undefined;
  readonly add: { readonly name: string; readonly busy: boolean; readonly error: string | undefined };
  /** A token fleet control just made: shown once, until dismissed. */
  readonly issued: OperatorToken | undefined;
  /** The operator the owner was asked about removing. */
  readonly removing: { readonly name: string; readonly busy: boolean; readonly error: string | undefined } | undefined;
  readonly notice: string | undefined;
}

export type Msg =
  | { readonly _tag: 'Known'; readonly me: SignedIn }
  | { readonly _tag: 'Listed'; readonly operators: readonly OperatorAccount[] }
  | { readonly _tag: 'ListFailed'; readonly reason: string; readonly status: number }
  | { readonly _tag: 'NameEdited'; readonly value: string }
  | { readonly _tag: 'Add' }
  | { readonly _tag: 'Added'; readonly issued: OperatorToken }
  | { readonly _tag: 'AddFailed'; readonly reason: string; readonly status: number }
  | { readonly _tag: 'Dismiss' }
  | { readonly _tag: 'AskRemove'; readonly name: string }
  | { readonly _tag: 'KeepThem' }
  | { readonly _tag: 'Remove' }
  | { readonly _tag: 'Removed'; readonly name: string }
  | { readonly _tag: 'RemoveFailed'; readonly name: string; readonly reason: string; readonly status: number };

const failed = (reason: string, status: number): Msg => ({ _tag: 'ListFailed', reason, status });

const list = (session: Session): Command<Msg> =>
  call<OperatorAccountList, Msg>(session, 'GET', '/v1/operators', {
    schema: OperatorAccountList, onSuccess: (l) => ({ _tag: 'Listed', operators: l.operators }), onFailure: failed, key: 'operators',
  });

/** A 401 means fleet control no longer knows the token: the shell signs out. */
const unauthorized = (status: number): Command<Msg>[] => (status === 401 ? [emitPage({ _tag: 'Unauthorized' })] : []);

export const FleetOperators = define<State, Msg, PageProps, PageOut>()('fleet-operators', {
  shadow: false,
  props: pageProps,
  init: (props) => [
    {
      me: undefined, operators: undefined, listError: undefined, add: { name: '', busy: false, error: undefined }, issued: undefined,
      removing: undefined, notice: undefined,
    },
    [
      call<SignedIn, Msg>(props.session, 'GET', '/v1/whoami', {
        schema: SignedIn, onSuccess: (me) => ({ _tag: 'Known', me }), onFailure: failed, key: 'whoami',
      }),
      list(props.session),
    ],
  ],
  intent: {
    NameEdited: ({ value }) => ({ _tag: 'NameEdited', value: value ?? '' }),
    Add: true,
    Dismiss: true,
    AskRemove: ({ target }) => {
      const name = target.getAttribute('value') ?? '';
      return name === '' ? undefined : { _tag: 'AskRemove', name };
    },
    KeepThem: true,
    Remove: true,
  },
  update: {
    Known: (s, m) => ({ ...s, me: m.me }),
    Listed: (s, m) => ({ ...s, operators: m.operators, listError: undefined }),
    ListFailed: (s, m) => [{ ...s, listError: m.reason }, unauthorized(m.status)],
    NameEdited: (s, m) => ({ ...s, add: { ...s.add, name: m.value, error: undefined } }),
    Add: (s, _m, { props }) => {
      const name = s.add.name.trim();
      if (s.me?.owner !== true || s.add.busy || name === '') {
        return s;
      }
      return [
        { ...s, notice: undefined, add: { ...s.add, busy: true, error: undefined } },
        [
          call<OperatorToken, Msg>(props.session, 'POST', '/v1/operators', {
            body: { name },
            schema: OperatorToken,
            onSuccess: (issued) => ({ _tag: 'Added', issued }),
            onFailure: (reason, status) => ({ _tag: 'AddFailed', reason, status }),
            key: 'add',
          }),
        ],
      ];
    },
    Added: (s, m, { props }) => [{ ...s, issued: m.issued, add: { name: '', busy: false, error: undefined } }, [list(props.session)]],
    AddFailed: (s, m) => [{ ...s, add: { ...s.add, busy: false, error: m.reason } }, unauthorized(m.status)],
    Dismiss: (s) => ({ ...s, issued: undefined }),
    AskRemove: (s, m) => (s.me?.owner === true ? { ...s, notice: undefined, removing: { name: m.name, busy: false, error: undefined } } : s),
    KeepThem: (s) => ({ ...s, removing: undefined }),
    Remove: (s, _m, { props }) => {
      const r = s.removing;
      if (r === undefined || r.busy) {
        return s;
      }
      return [
        { ...s, removing: { ...r, busy: true, error: undefined } },
        [
          call<unknown, Msg>(props.session, 'DELETE', `/v1/operators/${encodeURIComponent(r.name)}`, {
            onSuccess: () => ({ _tag: 'Removed', name: r.name }),
            onFailure: (reason, status) => ({ _tag: 'RemoveFailed', name: r.name, reason, status }),
            key: 'remove',
          }),
        ],
      ];
    },
    Removed: (s, m, { props }) => [
      { ...s, removing: undefined, notice: `Removed ${m.name}: their token no longer works.` },
      [list(props.session)],
    ],
    RemoveFailed: (s, m) =>
      s.removing?.name === m.name ? [{ ...s, removing: { ...s.removing, busy: false, error: m.reason } }, unauthorized(m.status)] : s,
  },
  view: (s, i) => html`
    ${s.notice === undefined ? nothing : html`<p role="status" class="notice">${s.notice}</p>`}
    ${s.issued === undefined
      ? nothing
      : html`<section class="issued" role="alert" aria-labelledby="issued">
          <h2 id="issued">The token of ${s.issued.operator.name}</h2>
          <p>This is shown once. Give it to them: they sign in to the console with it, or put it in <code>FLEET_TOKEN</code> for the CLI.</p>
          <p><code class="secret">${s.issued.token}</code></p>
          <button type="button" data-intent=${i.Dismiss}>Done</button>
        </section>`}
    <section aria-labelledby="operators">
      <h2 id="operators">Operators</h2>
      <p>
        ${s.me === undefined ? nothing : html`You are signed in as <strong>${s.me.name}</strong>. `}The owner signs in with the token in fleet
        control’s config, and gives each other person a token of their own, which can be taken back without changing anyone else’s.
      </p>
      ${s.listError === undefined ? nothing : html`<p role="alert">${s.listError}</p>`}
      ${s.operators === undefined
        ? html`<p role="status">Loading operators…</p>`
        : s.operators.length === 0
          ? html`<p>Nobody has a token of their own yet.</p>`
          : html`<table>
              <thead>
                <tr>
                  <th scope="col">Operator</th>
                  <th scope="col">Since (UTC)</th>
                  <th scope="col"><span class="visually-hidden">Actions</span></th>
                </tr>
              </thead>
              <tbody>
                ${each(s.operators, (o) => o.name, row, () => s.me?.owner === true)}
              </tbody>
            </table>`}
    </section>
    ${s.removing === undefined
      ? nothing
      : html`<section class="confirm" aria-labelledby="removing">
          <h2 id="removing">Remove ${s.removing.name}?</h2>
          <p>Their token stops working at once. Adding them again gives them a new one.</p>
          ${s.removing.error === undefined ? nothing : html`<p role="alert">${s.removing.error}</p>`}
          <div class="buttons">
            <button type="button" data-intent=${i.Remove} aria-busy=${s.removing.busy} ?disabled=${s.removing.busy}>Remove ${s.removing.name}</button>
            <button type="button" data-intent=${i.KeepThem}>Keep them</button>
          </div>
        </section>`}
    ${s.me === undefined
      ? nothing
      : s.me.owner
        ? html`<section aria-labelledby="add-operator">
            <h2 id="add-operator">Add an operator</h2>
            <form data-intent=${i.Add}>
              <label>
                Name
                <input name="name" required pattern="[a-z0-9][a-z0-9_\\-]{0,62}" value=${s.add.name} data-intent=${i.NameEdited} />
              </label>
              <button type="submit" aria-busy=${s.add.busy} ?disabled=${s.add.busy}>Add operator</button>
            </form>
            ${s.add.error === undefined ? nothing : html`<p role="alert">${s.add.error}</p>`}
          </section>`
        : html`<p>Only the owner adds and removes operators.</p>`}
  `,
});

const intents = intentsOf<typeof FleetOperators>();

// A row reads only its operator and whether the owner is looking.
function row(o: OperatorAccount, owner: boolean): TemplateResult {
  return html`
    <tr>
      <th scope="row">${o.name}</th>
      <td><time datetime=${o.created_at}>${o.created_at.slice(0, 10)} ${o.created_at.slice(11, 16)}</time></td>
      <td class="actions">${owner ? html`<button type="button" value=${o.name} data-intent=${intents.AskRemove}>Remove</button>` : nothing}</td>
    </tr>
  `;
}
