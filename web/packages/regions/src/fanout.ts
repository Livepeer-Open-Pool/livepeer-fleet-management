// One change made in several regions at once, such as the whole pool's terms
// or settings saved everywhere: each region is asked separately, and once
// all have answered the page says where it was done and names each region
// where it was not, with why.
import { html, nothing, type TemplateResult } from '@gyral/core';
import type { Region } from './regions.ts';

export interface FanOut {
  readonly what: string; // what was done, as the notice begins: Published, Saved
  readonly waiting: readonly string[]; // regions not answered yet, by id
  readonly done: readonly string[];
  readonly failed: readonly (readonly [string, string])[]; // region id, why
}

export const fanOut = (what: string, regions: readonly string[]): FanOut => ({ what, waiting: regions, done: [], failed: [] });

export const fanOutDone = (f: FanOut, region: string): FanOut => ({
  ...f,
  waiting: f.waiting.filter((r) => r !== region),
  done: [...f.done, region],
});

export const fanOutFailed = (f: FanOut, region: string, reason: string): FanOut => ({
  ...f,
  waiting: f.waiting.filter((r) => r !== region),
  failed: [...f.failed, [region, reason]],
});

/** Names in a sentence: US East; US East and EU West; A, B and C. */
export function names(list: readonly string[]): string {
  return list.length <= 1 ? (list[0] ?? '') : `${list.slice(0, -1).join(', ')} and ${list[list.length - 1]!}`;
}

/** Where the change was done, once every region has answered; and where it was not. */
export function fanOutView(regions: readonly Region[], f: FanOut | undefined): TemplateResult | typeof nothing {
  if (f === undefined || f.waiting.length > 0) {
    return nothing;
  }
  const name = (id: string): string => regions.find((r) => r.id === id)?.name ?? id;
  // In the regions' order, whatever order they answered in.
  const done = regions.filter((r) => f.done.includes(r.id)).map((r) => r.name);
  return html`
    ${done.length === 0 ? nothing : html`<p role="status" class="notice">${f.what} in ${names(done)}.</p>`}
    ${f.failed.length === 0
      ? nothing
      : html`<div role="alert">
          <p>Not done in every region:</p>
          <ul>${f.failed.map(([r, why]) => html`<li>${name(r)}: ${why}</li>`)}</ul>
        </div>`}
  `;
}
