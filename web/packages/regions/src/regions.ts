// The pool's regions, as /config.json names them, and what every page does
// with them: it asks each region's pool at once, shows each answer under its
// region's name, and names any region that did not answer, with why, while
// the rest of the page still works (docs/FRONTEND.md, rule 4).
import { html, nothing, outputs, prop, type Command, type TemplateResult } from '@gyral/core';
import { request, type HttpError } from '@gyral/http';
import { Error as ApiError } from '@lfm/contracts';
import { z } from 'zod';
import type { RequestHandlers } from '@gyral/http';

export const Region = z.object({
  id: z.string().regex(/^[a-z0-9][a-z0-9-]{0,31}$/),
  name: z.string().min(1).max(40),
  api: z.url(),
  /** Where the region's block explorer shows a transaction, with {tx} for its hash; none when the chain has no explorer. */
  tx_url: z
    .string()
    .regex(/^https?:\/\/[^\s{}]+\{tx\}[^\s{}]*$/, 'a block explorer address with {tx} for the hash')
    .optional(),
});
export type Region = z.infer<typeof Region>;

/** Where people can look a transaction up: the region's block explorer, if it names one. */
export const txURL = (region: Region, hash: string): string | undefined =>
  region.tx_url === undefined ? undefined : region.tx_url.replace('{tx}', encodeURIComponent(hash));

/** A transaction's hash, linked to the region's block explorer where it has one. */
export function tx(region: Region, hash: string): TemplateResult {
  const url = txURL(region, hash);
  const code = html`<code class="badge">${hash}</code>`;
  return url === undefined ? code : html`<a href=${url} rel="noopener noreferrer">${code}</a>`;
}

/** /config.json, at the site's root: the regions, in the order the site asks them. */
export const Config = z.object({ regions: z.array(Region).min(1) });

/** What every page acts with: the regions, and the operator's session token. */
export const Ctx = z.object({ regions: z.array(Region).readonly(), token: z.string() });
export type Ctx = z.infer<typeof Ctx>;

export const pageProps = { ctx: prop.value(Ctx, { required: true }) };
export interface PageProps {
  readonly ctx: Ctx;
}

/** A region no longer accepts the session: the shell signs the operator out. */
export type PageOut = { readonly _tag: 'Unauthorized' };
export const emitPage = outputs<PageOut>();

/** A 401 means the session has ended: tell the shell. */
export const unauthorized = (status: number): Command<never>[] => (status === 401 ? [emitPage({ _tag: 'Unauthorized' })] : []);

/** One region's answer to one question. */
export type Answer<T> =
  | { readonly _tag: 'Asking' }
  | { readonly _tag: 'Answered'; readonly value: T }
  | { readonly _tag: 'Failed'; readonly reason: string };

export type Answers<T> = Readonly<Record<string, Answer<T>>>;

export const asking = (regions: readonly Region[]): Answers<never> =>
  Object.fromEntries(regions.map((r) => [r.id, { _tag: 'Asking' } as const]));

export const answered = <T>(answers: Answers<T>, region: string, value: T): Answers<T> => ({
  ...answers,
  [region]: { _tag: 'Answered', value },
});

export const failed = <T>(answers: Answers<T>, region: string, reason: string): Answers<T> => ({
  ...answers,
  [region]: { _tag: 'Failed', reason },
});

/** The region's answer, once it has given one. */
export const valueIn = <T>(answers: Answers<T>, region: string): T | undefined => {
  const a = answers[region];
  return a?._tag === 'Answered' ? a.value : undefined;
};

type Method = 'GET' | 'POST' | 'PUT';

interface Call<O, M> {
  readonly body?: unknown;
  readonly schema?: RequestHandlers<O, M, M>['schema'];
  readonly onSuccess: (body: O) => M;
  readonly onFailure: (reason: string, status: number) => M;
  /** A lane of its own, so one region's or one row's request never cancels another's. */
  readonly key: string;
}

/** A request to one region's pool, as the operator, as a command. */
export function call<O, M>(region: Region, token: string | undefined, method: Method, path: string, c: Call<O, M>): Command<M> {
  return request<O, M, M>(
    {
      url: region.api.replace(/\/+$/, '') + path,
      method,
      ...(token === undefined ? {} : { headers: { Authorization: `Bearer ${token}` } }),
      ...(c.body === undefined ? {} : { body: c.body }),
    },
    {
      ...(c.schema === undefined ? {} : { schema: c.schema }),
      errorSchema: ApiError,
      onSuccess: c.onSuccess,
      onFailure: (error) => c.onFailure(reason(region, error), error._tag === 'HttpStatusError' ? error.status : 0),
      key: c.key,
    },
  );
}

/** Why a request to a region failed, for the operator to read. */
export function reason(region: Region, error: HttpError): string {
  switch (error._tag) {
    case 'HttpStatusError': {
      if (error.status === 401) {
        return `${region.name} no longer accepts your session.`;
      }
      const parsed = ApiError.safeParse(error.detail);
      return parsed.success ? parsed.data.error : `${region.name} answered ${String(error.status)}.`;
    }
    case 'HttpNetworkError':
      return `${region.name} did not answer.`;
    case 'HttpTimeoutError':
      return `${region.name} took too long to answer.`;
    case 'HttpDecodeError':
      return `${region.name} sent an answer the site could not read.`;
  }
}

/** The regions that failed to answer any of these questions, each with its first reason. */
export function unanswered(regions: readonly Region[], ...answers: readonly Answers<unknown>[]): readonly (readonly [Region, string])[] {
  return regions.flatMap((r) => {
    const failure = answers.map((a) => a[r.id]).find((a) => a?._tag === 'Failed');
    return failure?._tag === 'Failed' ? [[r, failure.reason] as const] : [];
  });
}

/** Says which regions did not answer, and why; nothing when every region did. */
export function regionNote(regions: readonly Region[], ...answers: readonly Answers<unknown>[]): TemplateResult | typeof nothing {
  const missing = unanswered(regions, ...answers);
  if (missing.length === 0) {
    return nothing;
  }
  return html`
    <div role="status" class="region-note">
      <p>Not every region answered. What they did not say is not shown.</p>
      <ul>${missing.map(([r, why]) => html`<li>${r.name}: ${why}</li>`)}</ul>
    </div>
  `;
}

/**
 * A section for each region that answered, under its name; a region still
 * asking shows that it is. A region that failed has no section: the note
 * names it.
 */
export function regionSections<T>(
  regions: readonly Region[],
  answers: Answers<T>,
  body: (region: Region, value: T) => TemplateResult,
): TemplateResult {
  return html`<div class="regions">
    ${regions.map((r) => {
      const a = answers[r.id];
      if (a === undefined || a._tag === 'Failed') {
        return nothing;
      }
      return html`<section aria-labelledby=${`region-${r.id}`} aria-busy=${a._tag === 'Asking'}>
        <h2 id=${`region-${r.id}`}>${r.name}</h2>
        ${a._tag === 'Asking' ? html`<p class="muted">Asking ${r.name}…</p>` : body(r, a.value)}
      </section>`;
    })}
  </div>`;
}

/** The region the address names with ?region=, if the site knows it. */
export const regionOf = (regions: readonly Region[], search: string): Region | undefined => {
  const id = new URLSearchParams(search).get('region');
  return regions.find((r) => r.id === id);
};

/** An amount in wei, in ETH for people: at most six decimals, trailing zeros dropped. */
export function eth(wei: string): string {
  const n = BigInt(wei);
  const whole = n / 10n ** 18n;
  const fraction = (n % 10n ** 18n).toString().padStart(18, '0').slice(0, 6).replace(/0+$/, '');
  return `${whole.toString()}${fraction === '' ? '' : `.${fraction}`} ETH`;
}

/** A time the pool gave, as a date and time in UTC; empty when it gave none. */
export const when = (iso: string): string => (iso === '' ? '' : `${iso.slice(0, 10)} ${iso.slice(11, 16)} UTC`);
