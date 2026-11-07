// The terms in force, live: the whole pool's once, and each region's own.
// Without scripts it says what it would show.
import { define, html, nothing, type TemplateResult } from '@gyral/core';
import { TermsInForce, type Terms } from '@lfm/contracts';
import { answered, asking, call, failed, regionNote, when, type Answers, type Region } from '@lfm/regions';
import { loadConfig, noConfig } from './site-config.ts';

export interface State {
  readonly regions: readonly Region[] | undefined;
  readonly terms: Answers<readonly Terms[]>;
  readonly error: string | undefined;
}

export type Msg =
  | { readonly _tag: 'Config'; readonly regions: readonly Region[] }
  | { readonly _tag: 'NoConfig' }
  | { readonly _tag: 'Terms'; readonly region: string; readonly terms: readonly Terms[] }
  | { readonly _tag: 'Failed'; readonly region: string; readonly reason: string };

export const PoolTerms = define<State, Msg>()('pool-terms', {
  shadow: false,
  init: () => [
    { regions: undefined, terms: {}, error: undefined },
    [loadConfig<Msg>((regions) => ({ _tag: 'Config', regions }), () => ({ _tag: 'NoConfig' }))],
  ],
  intent: {},
  update: {
    Config: (s, m) => [
      { ...s, regions: m.regions, terms: asking(m.regions) },
      m.regions.map((r) =>
        call(r, undefined, 'GET', '/v1/terms', {
          schema: TermsInForce,
          onSuccess: (t): Msg => ({ _tag: 'Terms', region: r.id, terms: t.terms }),
          onFailure: (reason): Msg => ({ _tag: 'Failed', region: r.id, reason }),
          key: `terms:${r.id}`,
        }),
      ),
    ],
    NoConfig: (s) => ({ ...s, error: noConfig }),
    Terms: (s, m) => ({ ...s, terms: answered(s.terms, m.region, m.terms) }),
    Failed: (s, m) => ({ ...s, terms: failed(s.terms, m.region, m.reason) }),
  },
  view: (s) => {
    if (s.regions === undefined) {
      return html`<p class="muted">${s.error ?? 'The terms in force load here.'}</p>`;
    }
    const answered = s.regions.flatMap((r) => {
      const a = s.terms[r.id];
      return a?._tag === 'Answered' ? [[r, a.value] as const] : [];
    });
    // Each region publishes the whole pool's terms; the first region's are shown.
    const global = answered.map(([, ts]) => ts.find((t) => t.scope === 'global')).find((t) => t !== undefined);
    return html`
      ${regionNote(s.regions, s.terms)}
      ${global === undefined ? nothing : terms('The pool’s terms', global)}
      ${answered.map(([r, ts]) => {
        const own = ts.find((t) => t.scope === 'regional');
        return own === undefined ? nothing : terms(`${r.name}’s own terms`, own);
      })}
    `;
  },
});

function terms(title: string, t: Terms): TemplateResult {
  return html`<section aria-labelledby=${`terms-${t.hash}`}>
    <h2 id=${`terms-${t.hash}`}>${title}</h2>
    <p class="muted">Version ${t.version}, published ${when(t.published_at)}.</p>
    <div class="terms-body">${t.body}</div>
  </section>`;
}
