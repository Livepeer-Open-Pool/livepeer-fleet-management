// Terms: what each region has in force, the whole pool's and its own, and
// publishing the next version. The whole pool's terms go to every region;
// a region's own go to the one region chosen, and only there.
import { define, html, intentsOf, nothing, type Command, type TemplateResult } from '@gyral/core';
import { Terms, TermsInForce } from '@lfm/contracts';
import { fanOut, fanOutDone, fanOutFailed, fanOutView, type FanOut } from '@lfm/regions';
import {
  answered, asking, call, failed, pageProps, regionNote, regionSections, unauthorized, when, type Answers, type Ctx, type PageOut,
  type PageProps, type Region,
} from '@lfm/regions';

type Scope = Terms['scope'];

export interface State {
  readonly terms: Answers<readonly Terms[]>;
  readonly scope: Scope;
  readonly region: string; // where a region's own terms go
  readonly body: string;
  readonly publishing: FanOut | undefined;
  readonly error: string | undefined;
}

export type Msg =
  | { readonly _tag: 'Listed'; readonly region: string; readonly terms: readonly Terms[] }
  | { readonly _tag: 'ListFailed'; readonly region: string; readonly reason: string; readonly status: number }
  | { readonly _tag: 'ScopeChosen'; readonly scope: Scope }
  | { readonly _tag: 'RegionChosen'; readonly region: string }
  | { readonly _tag: 'BodyEdited'; readonly value: string }
  | { readonly _tag: 'Publish' }
  | { readonly _tag: 'Published'; readonly region: string; readonly terms: Terms }
  | { readonly _tag: 'PublishFailed'; readonly region: string; readonly reason: string; readonly status: number };

const list = (ctx: Ctx, regions: readonly Region[]): Command<Msg>[] =>
  regions.map((r) =>
    call(r, ctx.token, 'GET', '/v1/terms', {
      schema: TermsInForce,
      onSuccess: (t): Msg => ({ _tag: 'Listed', region: r.id, terms: t.terms }),
      onFailure: (reason, status): Msg => ({ _tag: 'ListFailed', region: r.id, reason, status }),
      key: `list:${r.id}`,
    }),
  );

export const PoolTerms = define<State, Msg, PageProps, PageOut>()('pool-terms', {
  shadow: false,
  props: pageProps,
  init: (p) => [
    { terms: asking(p.ctx.regions), scope: 'global', region: p.ctx.regions[0]!.id, body: '', publishing: undefined, error: undefined },
    list(p.ctx, p.ctx.regions),
  ],
  intent: {
    ScopeChosen: ({ value }) => (value === 'global' || value === 'regional' ? { _tag: 'ScopeChosen', scope: value } : undefined),
    RegionChosen: ({ value }) => (value === undefined ? undefined : { _tag: 'RegionChosen', region: value }),
    BodyEdited: ({ value }) => ({ _tag: 'BodyEdited', value: value ?? '' }),
    Publish: true,
  },
  update: {
    Listed: (s, m) => ({ ...s, terms: answered(s.terms, m.region, m.terms) }),
    ListFailed: (s, m) => [{ ...s, terms: failed(s.terms, m.region, m.reason) }, unauthorized(m.status)],
    ScopeChosen: (s, m) => ({ ...s, scope: m.scope }),
    RegionChosen: (s, m) => ({ ...s, region: m.region }),
    BodyEdited: (s, m) => ({ ...s, body: m.value, error: undefined }),
    Publish: (s, _m, { props }) => {
      const body = s.body.trim();
      if (body === '' || (s.publishing !== undefined && s.publishing.waiting.length > 0)) {
        return s;
      }
      const to = s.scope === 'global' ? props.ctx.regions : props.ctx.regions.filter((r) => r.id === s.region);
      return [
        { ...s, publishing: fanOut('Published', to.map((r) => r.id)), error: undefined },
        to.map((r) =>
          call(r, props.ctx.token, 'POST', '/v1/terms', {
            body: { scope: s.scope, body },
            schema: Terms,
            onSuccess: (terms): Msg => ({ _tag: 'Published', region: r.id, terms }),
            onFailure: (reason, status): Msg => ({ _tag: 'PublishFailed', region: r.id, reason, status }),
            key: `publish:${r.id}`,
          }),
        ),
      ];
    },
    Published: (s, m, { props }) => {
      const publishing = s.publishing === undefined ? undefined : fanOutDone(s.publishing, m.region);
      const body = publishing?.waiting.length === 0 && publishing.failed.length === 0 ? '' : s.body;
      return [{ ...s, publishing, body }, list(props.ctx, props.ctx.regions.filter((r) => r.id === m.region))];
    },
    PublishFailed: (s, m) => [
      { ...s, publishing: s.publishing === undefined ? undefined : fanOutFailed(s.publishing, m.region, m.reason) },
      unauthorized(m.status),
    ],
  },
  view: (s, _i, { props }) => {
    const { regions } = props.ctx;
    return html`
      <h1>Terms</h1>
      ${regionNote(regions, s.terms)}
      ${regionSections(regions, s.terms, (r, terms) => inForce(r, terms))}
      ${publish(s, regions)}
    `;
  },
});

const i = intentsOf<typeof PoolTerms>();

function inForce(r: Region, terms: readonly Terms[]): TemplateResult {
  const of = (scope: Scope) => terms.find((t) => t.scope === scope);
  const one = (t: Terms | undefined, title: string, none: string) =>
    t === undefined
      ? html`<p class="muted">${none}</p>`
      : html`<details>
          <summary>${title}, version ${t.version}, published ${when(t.published_at)}</summary>
          <p class="terms-body">${t.body}</p>
          <p class="muted">sha256 <code>${t.hash}</code></p>
        </details>`;
  return html`
    ${one(of('global'), 'The whole pool’s terms', 'No terms published yet: no one can apply here.')}
    ${one(of('regional'), `${r.name}’s own terms`, `${r.name} has no terms of its own.`)}
  `;
}

function publish(s: State, regions: readonly Region[]): TemplateResult {
  const busy = s.publishing !== undefined && s.publishing.waiting.length > 0;
  return html`<section aria-labelledby="publish">
    <h2 id="publish">Publish new terms</h2>
    <p class="muted">Applicants sign the terms in force when they apply; members who joined before keep those they signed.</p>
    <form data-intent=${i.Publish}>
      <fieldset>
        <legend>Which terms</legend>
        <label class="check"><input type="radio" name="scope" value="global" ?checked=${s.scope === 'global'} data-intent=${i.ScopeChosen} />
          The whole pool’s terms, in every region</label>
        <label class="check"><input type="radio" name="scope" value="regional" ?checked=${s.scope === 'regional'} data-intent=${i.ScopeChosen} />
          One region’s own terms</label>
        ${s.scope === 'regional'
          ? html`<label>Region
              <select data-intent=${i.RegionChosen}>
                ${regions.map((r) => html`<option value=${r.id} ?selected=${s.region === r.id}>${r.name}</option>`)}
              </select>
            </label>`
          : nothing}
      </fieldset>
      <label class="wide">Text
        <textarea name="body" rows="10" required data-intent=${i.BodyEdited}>${s.body}</textarea>
      </label>
      <button type="submit" aria-busy=${busy} ?disabled=${busy}>Publish</button>
    </form>
    ${fanOutView(regions, s.publishing)}
  </section>`;
}
