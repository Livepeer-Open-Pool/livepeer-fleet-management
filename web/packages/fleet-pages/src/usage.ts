// The usage page: what each deployment or server served and earned, by day
// or by hour, over a range of days, from fleet control's usage summaries.
// Days and hours are UTC, as the summaries are.
import { define, type Command } from '@gyral/core';
import { every } from '@gyral/time';
import { UsageSummary, type UsageSummaryRow } from '@lfm/contracts';
import { call, type Session } from './api.ts';
import { emitPage, pageProps, type PageOut, type PageProps } from './page.ts';
import { view } from './usage-view.ts';

/** What the operator asks: grouped by, summed each, over days from and to, inclusive. */
export interface Query {
  readonly group: UsageSummary['group'];
  readonly period: UsageSummary['period'];
  readonly from: string; // YYYY-MM-DD
  readonly to: string; // YYYY-MM-DD
}

/** One key's usage over the whole range. */
export type Total = Omit<UsageSummaryRow, 'starts_at'>;

export interface State {
  /** Undefined until the page has read the clock, which sets the first range. */
  readonly query: Query | undefined;
  /** The last answer, kept while the next one loads. */
  readonly summary: UsageSummary | undefined;
  readonly busy: boolean;
  readonly error: string | undefined;
}

export type Msg =
  | { readonly _tag: 'Clock'; readonly now: number }
  | { readonly _tag: 'Changed'; readonly change: Partial<Query> }
  | { readonly _tag: 'Refresh' }
  | { readonly _tag: 'Summarized'; readonly query: Query; readonly summary: UsageSummary }
  | { readonly _tag: 'SummaryFailed'; readonly query: Query; readonly reason: string; readonly status: number };

const DAYS_SHOWN = 7;

/** The date n days after date, both YYYY-MM-DD; undefined when date is not one. */
function addDays(date: string, n: number): string | undefined {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(date);
  if (m === null) {
    return undefined;
  }
  const [y, mo, d] = [Number(m[1]), Number(m[2]), Number(m[3])];
  const day = new Date(Date.UTC(y, mo - 1, d));
  if (day.getUTCFullYear() !== y || day.getUTCMonth() !== mo - 1 || day.getUTCDate() !== d) {
    return undefined; // such as 2026-02-30
  }
  return new Date(Date.UTC(y, mo - 1, d + n)).toISOString().slice(0, 10);
}

const same = (a: Query | undefined, b: Query | undefined): boolean =>
  a !== undefined && b !== undefined && a.group === b.group && a.period === b.period && a.from === b.from && a.to === b.to;

/** A 401 means fleet control no longer knows the token: the shell signs out. */
const unauthorized = (status: number): Command<Msg>[] => (status === 401 ? [emitPage({ _tag: 'Unauthorized' })] : []);

/** The state asking q, and the request that asks it, when q is a range. */
function ask(s: State, q: Query, session: Session): State | [State, Command<Msg>[]] {
  const end = addDays(q.to, 1);
  if (addDays(q.from, 0) === undefined || end === undefined) {
    return { ...s, query: q, busy: false, error: 'Choose the first and the last day.' };
  }
  if (q.to < q.from) {
    return { ...s, query: q, busy: false, error: 'The range ends before it starts.' };
  }
  const params = new URLSearchParams({ group: q.group, period: q.period, from: `${q.from}T00:00:00Z`, to: `${end}T00:00:00Z` });
  return [
    { ...s, query: q, busy: true, error: undefined },
    [
      call<UsageSummary, Msg>(session, 'GET', `/v1/usage/summary?${params.toString()}`, {
        schema: UsageSummary,
        onSuccess: (summary) => ({ _tag: 'Summarized', query: q, summary }),
        onFailure: (reason, status) => ({ _tag: 'SummaryFailed', query: q, reason, status }),
        key: 'usage',
      }),
    ],
  ];
}

// Values are exact decimals of at most 18 places: summed as integers of 1e-18 dollars.
const ATTO = 10n ** 18n;
const toAtto = (usd: string): bigint => {
  const [whole = '0', frac = ''] = usd.split('.');
  return BigInt(whole) * ATTO + BigInt(frac.padEnd(18, '0'));
};
const fromAtto = (n: bigint): string => {
  const frac = (n % ATTO).toString().padStart(18, '0').replace(/0+$/, '');
  return frac === '' ? (n / ATTO).toString() : `${(n / ATTO).toString()}.${frac}`;
};

/** Each key's usage over all the rows, summed exactly, in key order. */
export function totals(rows: readonly UsageSummaryRow[]): Total[] {
  const by = new Map<string, { value: bigint; sessions: number; session_ms: number; requests: number }>();
  for (const r of rows) {
    const t = by.get(r.key) ?? { value: 0n, sessions: 0, session_ms: 0, requests: 0 };
    by.set(r.key, {
      value: t.value + toAtto(r.value_usd),
      sessions: t.sessions + r.sessions,
      session_ms: t.session_ms + r.session_ms,
      requests: t.requests + r.requests,
    });
  }
  return [...by.keys()].sort().map((key) => {
    const t = by.get(key)!;
    return { key, value_usd: fromAtto(t.value), sessions: t.sessions, session_ms: t.session_ms, requests: t.requests };
  });
}

/** A duration in the largest units that matter: 12 s, 4 min 12 s, 2 h 05 min. */
export function duration(ms: number): string {
  const s = Math.floor(ms / 1000);
  if (s < 60) {
    return `${String(s)} s`;
  }
  const m = Math.floor(s / 60);
  if (m < 60) {
    return `${String(m)} min ${String(s % 60)} s`;
  }
  return `${String(Math.floor(m / 60))} h ${String(m % 60).padStart(2, '0')} min`;
}

/** The summary's rows as a CSV file, for the operator's own accounting. */
export function csv(s: UsageSummary): string {
  const line = (cells: readonly (string | number)[]) => `${cells.join(',')}\r\n`;
  return (
    line(['starts_at', s.group, 'value_usd', 'sessions', 'session_ms', 'requests']) +
    s.rows.map((r) => line([r.starts_at, r.key, r.value_usd, r.sessions, r.session_ms, r.requests])).join('')
  );
}

/** The export's file name: what it holds, from its first day through its last. */
export function csvName(s: UsageSummary): string {
  const last = addDays(s.to.slice(0, 10), -1) ?? s.to.slice(0, 10);
  return `usage-by-${s.group}-by-${s.period}-${s.from.slice(0, 10)}-to-${last}.csv`;
}

const groups: readonly Query['group'][] = ['deployment', 'server'];
const periods: readonly Query['period'][] = ['day', 'hour'];

export const FleetUsage = define<State, Msg, PageProps, PageOut>()('fleet-usage', {
  shadow: false,
  props: pageProps,
  init: () => ({ query: undefined, summary: undefined, busy: false, error: undefined }),
  // The clock, read once: today sets the first range.
  subscriptions: (s) => (s.query === undefined ? [every(60_000, (now): Msg => ({ _tag: 'Clock', now }), 'usage:clock')] : []),
  intent: {
    Changed: ({ target, value }) => {
      const v = value ?? '';
      const group = groups.find((g) => g === v);
      const period = periods.find((p) => p === v);
      switch (target.getAttribute('name')) {
        case 'group':
          return group === undefined ? undefined : { _tag: 'Changed', change: { group } };
        case 'period':
          return period === undefined ? undefined : { _tag: 'Changed', change: { period } };
        case 'from':
          return { _tag: 'Changed', change: { from: v } };
        case 'to':
          return { _tag: 'Changed', change: { to: v } };
      }
      return undefined;
    },
    Refresh: true,
  },
  update: {
    Clock: (s, m, { props }) => {
      if (s.query !== undefined) {
        return s;
      }
      const today = new Date(m.now).toISOString().slice(0, 10);
      const from = addDays(today, 1 - DAYS_SHOWN) ?? today;
      return ask(s, { group: 'deployment', period: 'day', from, to: today }, props.session);
    },
    Changed: (s, m, { props }) => (s.query === undefined ? s : ask(s, { ...s.query, ...m.change }, props.session)),
    Refresh: (s, _m, { props }) => (s.query === undefined ? s : ask(s, s.query, props.session)),
    Summarized: (s, m) => (same(m.query, s.query) ? { ...s, summary: m.summary, busy: false, error: undefined } : s),
    SummaryFailed: (s, m) => (same(m.query, s.query) ? [{ ...s, busy: false, error: m.reason }, unauthorized(m.status)] : s),
  },
  view,
});
