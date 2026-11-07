// Every page's footer: whether each region's pool is answering. Without
// scripts it says what it would show.
import { define, html, type Command } from '@gyral/core';
import { answered, asking, call, failed, type Answers, type Region } from '@lfm/regions';
import { loadConfig, noConfig } from './site-config.ts';

export interface State {
  readonly regions: readonly Region[] | undefined;
  readonly up: Answers<true>;
  readonly error: string | undefined;
}

export type Msg =
  | { readonly _tag: 'Config'; readonly regions: readonly Region[] }
  | { readonly _tag: 'NoConfig' }
  | { readonly _tag: 'Up'; readonly region: string }
  | { readonly _tag: 'Down'; readonly region: string; readonly reason: string };

const health = (r: Region): Command<Msg> =>
  call(r, undefined, 'GET', '/healthz', {
    onSuccess: (): Msg => ({ _tag: 'Up', region: r.id }),
    onFailure: (reason): Msg => ({ _tag: 'Down', region: r.id, reason }),
    key: `health:${r.id}`,
  });

export const RegionStatus = define<State, Msg>()('region-status', {
  shadow: false,
  init: () => [
    { regions: undefined, up: {}, error: undefined },
    [loadConfig<Msg>((regions) => ({ _tag: 'Config', regions }), () => ({ _tag: 'NoConfig' }))],
  ],
  intent: {},
  update: {
    Config: (s, m) => [{ ...s, regions: m.regions, up: asking(m.regions) }, m.regions.map(health)],
    NoConfig: (s) => ({ ...s, error: noConfig }),
    Up: (s, m) => ({ ...s, up: answered(s.up, m.region, true) }),
    Down: (s, m) => ({ ...s, up: failed(s.up, m.region, m.reason) }),
  },
  view: (s) => {
    if (s.regions === undefined) {
      return html`<p class="muted">${s.error ?? 'Whether each region is answering loads here.'}</p>`;
    }
    return html`<ul aria-label="The pool’s regions" class="region-status">
      ${s.regions.map((r) => {
        const a = s.up[r.id];
        const word = a?._tag === 'Answered' ? 'up' : a?._tag === 'Failed' ? 'not answering' : 'asking';
        return html`<li>${r.name} <span class=${`state-${word.replace(' ', '-')}`}>${word}</span></li>`;
      })}
    </ul>`;
  },
});
