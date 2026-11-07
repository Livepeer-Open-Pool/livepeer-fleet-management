// Settings: each region's commission and whether its payouts wait for the
// operator's approval, in a form per region, which saves in that region or
// in every region. A week closes at the commission in force when it closes.
import { define, html, intentsOf, type Command, type TemplateResult } from '@gyral/core';
import { Settings } from '@lfm/contracts';
import { fractionToPercent, percentToFraction } from './commission.ts';
import { fanOut, fanOutDone, fanOutFailed, fanOutView, type FanOut } from '@lfm/regions';
import {
  answered, asking, call, failed, pageProps, regionNote, regionSections, unauthorized, type Answers, type Ctx, type PageOut,
  type PageProps, type Region,
} from '@lfm/regions';
import { alert } from './decide.ts';

/** A region's form, bound to state. */
export interface Draft {
  readonly percent: string;
  readonly approval: boolean;
  readonly everywhere: boolean;
}

export interface State {
  readonly settings: Answers<Settings>;
  readonly drafts: Readonly<Record<string, Draft>>;
  readonly saving: FanOut | undefined;
  readonly errors: Readonly<Record<string, string>>; // a form's own problem, by region
}

export type Msg =
  | { readonly _tag: 'Got'; readonly region: string; readonly settings: Settings }
  | { readonly _tag: 'GetFailed'; readonly region: string; readonly reason: string; readonly status: number }
  | { readonly _tag: 'Edited'; readonly region: string; readonly field: keyof Draft; readonly value: string | boolean }
  | { readonly _tag: 'Save'; readonly region: string }
  | { readonly _tag: 'Saved'; readonly region: string; readonly settings: Settings }
  | { readonly _tag: 'SaveFailed'; readonly region: string; readonly reason: string; readonly status: number };

const get = (ctx: Ctx, regions: readonly Region[]): Command<Msg>[] =>
  regions.map((r) =>
    call(r, ctx.token, 'GET', '/v1/settings', {
      schema: Settings,
      onSuccess: (settings): Msg => ({ _tag: 'Got', region: r.id, settings }),
      onFailure: (reason, status): Msg => ({ _tag: 'GetFailed', region: r.id, reason, status }),
      key: `get:${r.id}`,
    }),
  );

const draftOf = (s: Settings): Draft => ({ percent: fractionToPercent(s.commission), approval: s.batches_need_approval, everywhere: false });

const fields = ['percent', 'approval', 'everywhere'] as const;

export const PoolSettings = define<State, Msg, PageProps, PageOut>()('pool-settings', {
  shadow: false,
  props: pageProps,
  init: (p) => [{ settings: asking(p.ctx.regions), drafts: {}, saving: undefined, errors: {} }, get(p.ctx, p.ctx.regions)],
  intent: {
    Edited: ({ target, value, checked }) => {
      const region = target.getAttribute('data-region');
      const field = fields.find((f) => f === target.getAttribute('name'));
      if (region === null || field === undefined) {
        return undefined;
      }
      return { _tag: 'Edited', region, field, value: field === 'percent' ? (value ?? '') : checked === true };
    },
    Save: ({ target }) => {
      const region = target.getAttribute('data-region');
      return region === null ? undefined : { _tag: 'Save', region };
    },
  },
  update: {
    Got: (s, m) => ({ ...s, settings: answered(s.settings, m.region, m.settings), drafts: { ...s.drafts, [m.region]: draftOf(m.settings) } }),
    GetFailed: (s, m) => [{ ...s, settings: failed(s.settings, m.region, m.reason) }, unauthorized(m.status)],
    Edited: (s, m) => {
      const draft = s.drafts[m.region];
      return draft === undefined ? s : { ...s, drafts: { ...s.drafts, [m.region]: { ...draft, [m.field]: m.value } } };
    },
    Save: (s, m, { props }) => {
      const draft = s.drafts[m.region];
      if (draft === undefined || (s.saving !== undefined && s.saving.waiting.length > 0)) {
        return s;
      }
      const commission = percentToFraction(draft.percent);
      if (commission === undefined) {
        return { ...s, errors: { ...s.errors, [m.region]: 'Give the commission as a percentage below 100, such as 15.' } };
      }
      const to = draft.everywhere ? props.ctx.regions : props.ctx.regions.filter((r) => r.id === m.region);
      return [
        { ...s, saving: fanOut('Saved', to.map((r) => r.id)), errors: {} },
        to.map((r) =>
          call(r, props.ctx.token, 'PUT', '/v1/settings', {
            body: { commission, batches_need_approval: draft.approval },
            schema: Settings,
            onSuccess: (settings): Msg => ({ _tag: 'Saved', region: r.id, settings }),
            onFailure: (reason, status): Msg => ({ _tag: 'SaveFailed', region: r.id, reason, status }),
            key: `save:${r.id}`,
          }),
        ),
      ];
    },
    // Each form shows what its region now holds.
    Saved: (s, m) => ({
      ...s,
      saving: s.saving === undefined ? undefined : fanOutDone(s.saving, m.region),
      settings: answered(s.settings, m.region, m.settings),
      drafts: { ...s.drafts, [m.region]: draftOf(m.settings) },
    }),
    SaveFailed: (s, m, { props }) => [
      { ...s, saving: s.saving === undefined ? undefined : fanOutFailed(s.saving, m.region, m.reason) },
      [...get(props.ctx, props.ctx.regions.filter((r) => r.id === m.region)), ...unauthorized(m.status)],
    ],
  },
  view: (s, _i, { props }) => {
    const { regions } = props.ctx;
    const busy = s.saving !== undefined && s.saving.waiting.length > 0;
    return html`
      <h1>Settings</h1>
      ${regionNote(regions, s.settings)}
      ${fanOutView(regions, s.saving)}
      ${regionSections(regions, s.settings, (r) => form(r, s.drafts[r.id], busy, s.errors[r.id]))}
    `;
  },
});

const i = intentsOf<typeof PoolSettings>();

function form(r: Region, d: Draft | undefined, busy: boolean, error: string | undefined): TemplateResult {
  if (d === undefined) {
    return html`<p class="muted">Asking ${r.name}…</p>`;
  }
  return html`<form data-intent=${i.Save} data-region=${r.id}>
    <label>Commission, in percent
      <input name="percent" inputmode="decimal" required value=${d.percent} data-region=${r.id} data-intent=${i.Edited} />
    </label>
    <label class="check"><input type="checkbox" name="approval" ?checked=${d.approval} data-region=${r.id} data-intent=${i.Edited} />
      Payouts wait for your approval</label>
    <label class="check"><input type="checkbox" name="everywhere" ?checked=${d.everywhere} data-region=${r.id} data-intent=${i.Edited} />
      Save these settings in every region</label>
    <button type="submit" aria-busy=${busy} ?disabled=${busy}>Save ${r.name}’s settings</button>
    ${alert(error)}
  </form>`;
}
