// The leaderboard, live: members ranked by what the pool paid them, added up
// across every region by the address they are paid at, for the last week or
// since the pool began. Without scripts it says what it would show.
import { define, html, intentsOf, nothing, type Command, type TemplateResult } from '@gyral/core';
import { Leaderboard, type Leader } from '@lfm/contracts';
import { answered, asking, call, eth, failed, regionNote, type Answers, type Region } from '@lfm/regions';
import { loadConfig, noConfig } from './site-config.ts';

export type Period = Leaderboard['period'];

/** One member across the regions they earned in. */
export interface Row {
  readonly displayName: string;
  readonly address: string;
  readonly earnedWei: string;
  readonly regions: readonly string[]; // names, in order
  readonly weeks: number;
}

/**
 * The regions' boards as one: a member's lines added up by their address,
 * ranked by what they earned, then by name. A member's name is the one the
 * first region in the list gives.
 */
export function combine(boards: readonly (readonly [Region, readonly Leader[]])[]): readonly Row[] {
  const rows = new Map<string, { displayName: string; address: string; earned: bigint; regions: string[]; weeks: number }>();
  for (const [region, leaders] of boards) {
    for (const l of leaders) {
      const key = l.address.toLowerCase();
      const row = rows.get(key) ?? { displayName: l.display_name, address: l.address, earned: 0n, regions: [], weeks: 0 };
      row.earned += BigInt(l.earned_wei);
      row.regions.push(region.name);
      row.weeks += l.weeks;
      rows.set(key, row);
    }
  }
  return [...rows.values()]
    .sort((a, b) => (a.earned === b.earned ? a.displayName.localeCompare(b.displayName) : a.earned > b.earned ? -1 : 1))
    .map((r) => ({ displayName: r.displayName, address: r.address, earnedWei: r.earned.toString(), regions: [...r.regions].sort(), weeks: r.weeks }));
}

export interface State {
  readonly regions: readonly Region[] | undefined;
  readonly period: Period;
  readonly boards: Answers<Leaderboard>;
  readonly error: string | undefined;
}

export type Msg =
  | { readonly _tag: 'Config'; readonly regions: readonly Region[] }
  | { readonly _tag: 'NoConfig' }
  | { readonly _tag: 'Period'; readonly period: Period }
  | { readonly _tag: 'Board'; readonly region: string; readonly board: Leaderboard }
  | { readonly _tag: 'Failed'; readonly region: string; readonly reason: string };

const ask = (regions: readonly Region[], period: Period): Command<Msg>[] =>
  regions.map((r) =>
    call(r, undefined, 'GET', `/v1/public/leaderboard?period=${period}`, {
      schema: Leaderboard,
      onSuccess: (board): Msg => ({ _tag: 'Board', region: r.id, board }),
      onFailure: (reason): Msg => ({ _tag: 'Failed', region: r.id, reason }),
      key: `board:${r.id}`,
    }),
  );

export const PoolLeaderboard = define<State, Msg>()('pool-leaderboard', {
  shadow: false,
  init: () => [
    { regions: undefined, period: 'last_week', boards: {}, error: undefined },
    [loadConfig<Msg>((regions) => ({ _tag: 'Config', regions }), () => ({ _tag: 'NoConfig' }))],
  ],
  intent: {
    Period: ({ value }) => (value === 'last_week' || value === 'all' ? { _tag: 'Period', period: value } : undefined),
  },
  update: {
    Config: (s, m) => [{ ...s, regions: m.regions, boards: asking(m.regions) }, ask(m.regions, s.period)],
    NoConfig: (s) => ({ ...s, error: noConfig }),
    Period: (s, m) => (s.regions === undefined ? s : [{ ...s, period: m.period, boards: asking(s.regions) }, ask(s.regions, m.period)]),
    Board: (s, m) => (m.board.period === s.period ? { ...s, boards: answered(s.boards, m.region, m.board) } : s),
    Failed: (s, m) => ({ ...s, boards: failed(s.boards, m.region, m.reason) }),
  },
  view: (s) => (s.regions === undefined ? html`<p class="muted">${s.error ?? 'The leaderboard loads here.'}</p>` : board(s, s.regions)),
});

const i = intentsOf<typeof PoolLeaderboard>();

function board(s: State, regions: readonly Region[]): TemplateResult {
  const answered = regions.flatMap((r) => {
    const a = s.boards[r.id];
    return a?._tag === 'Answered' ? [[r, a.value] as const] : [];
  });
  const rows = combine(answered.map(([r, b]) => [r, b.leaders] as const));
  return html`
    <fieldset class="period">
      <legend>Show what members earned</legend>
      <label class="check"><input type="radio" name="period" value="last_week" ?checked=${s.period === 'last_week'} data-intent=${i.Period} /> last week</label>
      <label class="check"><input type="radio" name="period" value="all" ?checked=${s.period === 'all'} data-intent=${i.Period} /> since the pool began</label>
    </fieldset>
    ${regionNote(regions, s.boards)}
    ${s.period === 'last_week'
      ? html`<ul class="muted weeks">${answered.map(([r, b]) => html`<li>${r.name}: ${b.week_start === '' ? 'no week has closed yet.' : `the week of ${b.week_start}.`}</li>`)}</ul>`
      : nothing}
    ${rows.length === 0
      ? html`<p class="muted">No member has been paid for this yet.</p>`
      : html`<div class="scroll"><table>
          <caption>Members by what they earned</caption>
          <thead><tr><th scope="col" class="number">Rank</th><th scope="col">Member</th><th scope="col" class="number">Earned</th><th scope="col">Regions</th><th scope="col" class="number">Weeks</th></tr></thead>
          <tbody>
            ${rows.map(
              (r, n) => html`<tr>
                <td class="number">${n + 1}</td>
                <th scope="row">${r.displayName} <code class="badge">${r.address.slice(0, 6)}…${r.address.slice(-4)}</code></th>
                <td class="number">${eth(r.earnedWei)}</td>
                <td>${r.regions.join(', ')}</td>
                <td class="number">${r.weeks}</td>
              </tr>`,
            )}
          </tbody>
        </table></div>`}
  `;
}
