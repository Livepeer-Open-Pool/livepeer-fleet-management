// Applying to join a region: the terms in force there, a display name and
// each server with its GPUs. The pool writes the text that names all of it,
// the wallet signs that text, and the pool keeps the application only if the
// signature covers exactly what was sent.
import { define, html, intentsOf, nothing, prop, type Command, type TemplateResult } from '@gyral/core';
import { Application, ApplicationMessage, TermsInForce, type Terms } from '@lfm/contracts';
import { answered, asking, call, failed, regionNote, valueIn, type Answers, type Region } from '@lfm/regions';
import { z } from 'zod';
import { MemberCtx, type PageOut } from './ctx.ts';
import { pages } from './routes.ts';
import { unauthorized } from './session.ts';
import { walletCommand, walletReason, type Signed, type WalletError } from './wallet.ts';

export interface ServerDraft {
  readonly label: string;
  readonly model: string;
  readonly count: string;
}

const emptyServer: ServerDraft = { label: '', model: '', count: '1' };

export interface Props {
  readonly ctx: MemberCtx;
  readonly region?: string | undefined; // the region the address names
}

export interface State {
  readonly region: string;
  readonly terms: Answers<readonly Terms[]>;
  readonly name: string;
  readonly servers: readonly ServerDraft[];
  readonly accepted: boolean;
  readonly busy: boolean;
  readonly error: string | undefined;
  readonly sent: { readonly region: string; readonly name: string; readonly servers: number } | undefined;
}

export type Msg =
  | { readonly _tag: 'RegionChosen'; readonly region: string }
  | { readonly _tag: 'Terms'; readonly region: string; readonly terms: readonly Terms[] }
  | { readonly _tag: 'TermsFailed'; readonly region: string; readonly reason: string; readonly status: number }
  | { readonly _tag: 'NameEdited'; readonly value: string }
  | { readonly _tag: 'ServerEdited'; readonly index: number; readonly field: keyof ServerDraft; readonly value: string }
  | { readonly _tag: 'AddServer' }
  | { readonly _tag: 'RemoveServer'; readonly index: number }
  | { readonly _tag: 'Accepted'; readonly checked: boolean }
  | { readonly _tag: 'Send' }
  | { readonly _tag: 'Message'; readonly message: string }
  | { readonly _tag: 'Signed'; readonly signed: Signed }
  | { readonly _tag: 'WalletFailed'; readonly error: WalletError }
  | { readonly _tag: 'Sent'; readonly application: Application }
  | { readonly _tag: 'Failed'; readonly reason: string; readonly status: number };

const terms = (ctx: MemberCtx, r: Region): Command<Msg> =>
  call(r, undefined, 'GET', '/v1/terms', {
    schema: TermsInForce,
    onSuccess: (t): Msg => ({ _tag: 'Terms', region: r.id, terms: t.terms }),
    onFailure: (reason, status): Msg => ({ _tag: 'TermsFailed', region: r.id, reason, status }),
    key: `terms:${r.id}`,
  });

const regionIn = (ctx: MemberCtx, id: string): Region => ctx.regions.find((r) => r.id === id) ?? ctx.regions[0]!;

/** The draft the pool writes its text from: trimmed, with each server's GPUs. */
const draftOf = (s: State) => ({
  display_name: s.name.trim(),
  servers: s.servers.map((x) => ({ label: x.label.trim(), gpus: [{ model: x.model.trim(), count: Number(x.count) }] })),
});

const fields = ['label', 'model', 'count'] as const;

/** Models the GPU field suggests; any other is fine. */
const gpuModels = ['NVIDIA RTX 3060', 'NVIDIA RTX 3090', 'NVIDIA RTX 4090', 'NVIDIA RTX 5090', 'NVIDIA L40S', 'NVIDIA A100', 'NVIDIA H100'];

export const MemberApply = define<State, Msg, Props, PageOut>()('member-apply', {
  shadow: false,
  props: { ctx: prop.value(MemberCtx, { required: true }), region: prop.value(z.string()) },
  init: (p) => {
    const r = regionIn(p.ctx, p.region ?? '');
    return [
      { region: r.id, terms: asking([r]), name: '', servers: [emptyServer], accepted: false, busy: false, error: undefined, sent: undefined },
      [terms(p.ctx, r)],
    ];
  },
  intent: {
    RegionChosen: ({ value }) => (value === undefined ? undefined : { _tag: 'RegionChosen', region: value }),
    NameEdited: ({ value }) => ({ _tag: 'NameEdited', value: value ?? '' }),
    ServerEdited: ({ target, value }) => {
      const index = Number(target.getAttribute('data-index'));
      const field = fields.find((f) => f === target.getAttribute('name'));
      return field === undefined || !Number.isInteger(index) ? undefined : { _tag: 'ServerEdited', index, field, value: value ?? '' };
    },
    AddServer: true,
    RemoveServer: ({ target }) => ({ _tag: 'RemoveServer', index: Number(target.getAttribute('data-index')) }),
    Accepted: ({ checked }) => ({ _tag: 'Accepted', checked: checked === true }),
    Send: true,
  },
  update: {
    RegionChosen: (s, m, { props }) => {
      const r = regionIn(props.ctx, m.region);
      return [{ ...s, region: r.id, accepted: false, error: undefined, terms: { ...s.terms, ...asking([r]) } }, [terms(props.ctx, r)]];
    },
    Terms: (s, m) => ({ ...s, terms: answered(s.terms, m.region, m.terms) }),
    TermsFailed: (s, m) => ({ ...s, terms: failed(s.terms, m.region, m.reason) }),
    NameEdited: (s, m) => ({ ...s, name: m.value }),
    ServerEdited: (s, m) => ({ ...s, servers: s.servers.map((x, n) => (n === m.index ? { ...x, [m.field]: m.value } : x)) }),
    AddServer: (s) => (s.servers.length >= 20 ? s : { ...s, servers: [...s.servers, emptyServer] }),
    RemoveServer: (s, m) => (s.servers.length <= 1 ? s : { ...s, servers: s.servers.filter((_, n) => n !== m.index) }),
    // Changing the region asks for its terms to be accepted again.
    Accepted: (s, m) => ({ ...s, accepted: m.checked }),
    Send: (s, _m, { props }) => {
      if (s.busy || !s.accepted) {
        return s;
      }
      return [
        { ...s, busy: true, error: undefined },
        [
          call(regionIn(props.ctx, s.region), props.ctx.token, 'POST', '/v1/applications/message', {
            body: draftOf(s),
            schema: ApplicationMessage,
            onSuccess: (m): Msg => ({ _tag: 'Message', message: m.message }),
            onFailure: (reason, status): Msg => ({ _tag: 'Failed', reason, status }),
            key: 'apply',
          }),
        ],
      ];
    },
    Message: (s, m, { props }) => [
      s,
      [walletCommand<Msg>({ _tag: 'Sign', address: props.ctx.address, message: m.message }, (signed) => ({ _tag: 'Signed', signed }), (error) => ({ _tag: 'WalletFailed', error }))],
    ],
    Signed: (s, m, { props }) => [
      s,
      [
        call(regionIn(props.ctx, s.region), props.ctx.token, 'POST', '/v1/applications', {
          body: { ...draftOf(s), signature: m.signed.signature },
          schema: Application,
          onSuccess: (application): Msg => ({ _tag: 'Sent', application }),
          onFailure: (reason, status): Msg => ({ _tag: 'Failed', reason, status }),
          key: 'apply',
        }),
      ],
    ],
    WalletFailed: (s, m) => ({ ...s, busy: false, error: walletReason(m.error) }),
    Sent: (s, m, { props }) => ({
      ...s,
      busy: false,
      sent: { region: regionIn(props.ctx, s.region).name, name: m.application.display_name, servers: m.application.servers.length },
    }),
    Failed: (s, m) => [{ ...s, busy: false, error: m.reason }, unauthorized(m.status)],
  },
  view: (s, _i, { props }) => (s.sent === undefined ? form(s, props.ctx) : sent(s.sent)),
});

const i = intentsOf<typeof MemberApply>();

function sent(x: NonNullable<State['sent']>): TemplateResult {
  return html`
    <h1>Apply to join Open Pool</h1>
    <div role="status" class="notice">
      <p>Your application was sent.</p>
      <p>You applied in ${x.region} as ${x.name}, with ${x.servers === 1 ? '1 server' : `${String(x.servers)} servers`}. The operator decides; your overview shows when they have.</p>
    </div>
    <p><a href=${pages.href('overview', {})}>Go to your overview</a></p>
  `;
}

function form(s: State, ctx: MemberCtx): TemplateResult {
  const r = regionIn(ctx, s.region);
  const inForce = valueIn(s.terms, r.id);
  const noTerms = inForce !== undefined && !inForce.some((t) => t.scope === 'global');
  return html`
    <h1>Apply to join Open Pool</h1>
    <form data-intent=${i.Send}>
      <label>Region
        <select data-intent=${i.RegionChosen}>
          ${ctx.regions.map((x) => html`<option value=${x.id} ?selected=${x.id === s.region}>${x.name}</option>`)}
        </select>
      </label>
      <section aria-labelledby="terms" class="wide terms">
        <h2 id="terms">The terms in ${r.name}</h2>
        ${regionNote([r], s.terms)}
        ${inForce === undefined ? html`<p class="muted">Reading ${r.name}’s terms…</p>` : termsView(r, inForce)}
      </section>
      <label>Display name
        <input name="display_name" required maxlength="40" autocomplete="nickname" value=${s.name} data-intent=${i.NameEdited} />
      </label>
      ${s.servers.map((x, n) => server(x, n, s.servers.length))}
      <datalist id="gpu-models">
        ${gpuModels.map((m) => html`<option value=${m}></option>`)}
      </datalist>
      <p class="wide"><button type="button" data-intent=${i.AddServer}>Add another server</button></p>
      <label class="check wide">
        <input type="checkbox" required ?checked=${s.accepted} ?disabled=${inForce === undefined || noTerms} data-intent=${i.Accepted} />
        I have read these terms and accept them
      </label>
      <p class="wide muted">Your wallet signs the application: its text names ${r.name}, your address, every server and these terms. Payouts go to the address you sign with, which cannot be changed.</p>
      <p class="wide"><button type="submit" aria-busy=${s.busy} ?disabled=${s.busy || noTerms}>Sign and send application</button></p>
      ${s.error === undefined ? nothing : html`<p role="alert" class="wide">${s.error}</p>`}
    </form>
  `;
}

function termsView(r: Region, terms: readonly Terms[]): TemplateResult {
  const global = terms.find((t) => t.scope === 'global');
  const regional = terms.find((t) => t.scope === 'regional');
  if (global === undefined) {
    return html`<p class="error">${r.name} has published no terms yet, so no one can apply there.</p>`;
  }
  return html`
    <h3>Open Pool’s terms, version ${global.version}</h3>
    <p class="terms-body">${global.body}</p>
    ${regional === undefined
      ? html`<p class="muted">${r.name} has no terms of its own.</p>`
      : html`<h3>${r.name}’s own terms, version ${regional.version}</h3><p class="terms-body">${regional.body}</p>`}
  `;
}

function server(x: ServerDraft, n: number, of: number): TemplateResult {
  const index = String(n);
  return html`<fieldset>
    <legend>Server ${n + 1}</legend>
    <label>Name for this server
      <input name="label" required maxlength="40" value=${x.label} data-index=${index} data-intent=${i.ServerEdited} />
    </label>
    <label>GPU model
      <input name="model" required maxlength="64" list="gpu-models" value=${x.model} data-index=${index} data-intent=${i.ServerEdited} />
    </label>
    <label>How many
      <input name="count" type="number" required min="1" max="16" step="1" value=${x.count} data-index=${index} data-intent=${i.ServerEdited} />
    </label>
    ${of > 1 ? html`<button type="button" data-index=${index} data-intent=${i.RemoveServer}>Remove this server</button>` : nothing}
  </fieldset>`;
}
