// What each region pays, live: whether it takes applications, its
// commission, its members, and how its weeks are paid. Without scripts it
// says what it would show.
import { define, html, nothing } from '@gyral/core';
import { PublicPool } from '@lfm/contracts';
import { answered, asking, call, failed, fractionToPercent, regionNote, type Answers, type Region } from '@lfm/regions';
import { loadConfig, noConfig } from './site-config.ts';

export interface State {
  readonly regions: readonly Region[] | undefined;
  readonly facts: Answers<PublicPool>;
  readonly error: string | undefined;
}

export type Msg =
  | { readonly _tag: 'Config'; readonly regions: readonly Region[] }
  | { readonly _tag: 'NoConfig' }
  | { readonly _tag: 'Facts'; readonly region: string; readonly facts: PublicPool }
  | { readonly _tag: 'Failed'; readonly region: string; readonly reason: string };

export const PoolFacts = define<State, Msg>()('pool-facts', {
  shadow: false,
  init: () => [
    { regions: undefined, facts: {}, error: undefined },
    [loadConfig<Msg>((regions) => ({ _tag: 'Config', regions }), () => ({ _tag: 'NoConfig' }))],
  ],
  intent: {},
  update: {
    Config: (s, m) => [
      { ...s, regions: m.regions, facts: asking(m.regions) },
      m.regions.map((r) =>
        call(r, undefined, 'GET', '/v1/public/pool', {
          schema: PublicPool,
          onSuccess: (facts): Msg => ({ _tag: 'Facts', region: r.id, facts }),
          onFailure: (reason): Msg => ({ _tag: 'Failed', region: r.id, reason }),
          key: `facts:${r.id}`,
        }),
      ),
    ],
    NoConfig: (s) => ({ ...s, error: noConfig }),
    Facts: (s, m) => ({ ...s, facts: answered(s.facts, m.region, m.facts) }),
    Failed: (s, m) => ({ ...s, facts: failed(s.facts, m.region, m.reason) }),
  },
  view: (s) => {
    if (s.regions === undefined) {
      return html`<p class="muted">${s.error ?? 'Each region’s commission, and whether it takes applications, load here.'}</p>`;
    }
    const answered = s.regions.flatMap((r) => {
      const a = s.facts[r.id];
      return a?._tag === 'Answered' ? [[r, a.value] as const] : [];
    });
    return html`
      ${regionNote(s.regions, s.facts)}
      ${answered.length === 0
        ? nothing
        : html`<div class="scroll"><table>
            <caption>The pool’s regions</caption>
            <thead><tr><th scope="col">Region</th><th scope="col">Applications</th><th scope="col" class="number">Commission</th><th scope="col" class="number">Members</th><th scope="col">Weekly payouts</th></tr></thead>
            <tbody>
              ${answered.map(
                ([r, f]) => html`<tr>
                  <th scope="row">${r.name}</th>
                  <td>${f.applying ? 'open' : 'closed'}</td>
                  <td class="number">${fractionToPercent(f.commission)}%</td>
                  <td class="number">${f.members}</td>
                  <td>${f.batches_need_approval ? 'approved by the operator, then sent' : 'sent when the week closes'}</td>
                </tr>`,
              )}
            </tbody>
          </table></div>`}
    `;
  },
});
