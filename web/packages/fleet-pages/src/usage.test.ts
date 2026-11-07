import { http } from '@gyral/http';
import { initial, inputsFor, outputsIn, step, subscriptionsFor } from '@gyral/testing';
import type { UsageSummary, UsageSummaryRow } from '@lfm/contracts';
import { describe, expect, it } from 'vitest';
import { FleetUsage, csv, csvName, duration, totals, type Query, type State } from './usage.ts';

const spec = FleetUsage.spec;
const api = 'https://fleet.example.com';
const props = { session: { api, token: 'tok' } };
const requests = (commands: Parameters<typeof inputsFor>[0]) => inputsFor(commands, http);

// Saturday 7 November 2026, 15:30 UTC.
const now = Date.UTC(2026, 10, 7, 15, 30);
const week: Query = { group: 'deployment', period: 'day', from: '2026-11-01', to: '2026-11-07' };
const summaryUrl = (q: string) => `${api}/v1/usage/summary?${q}`;

const row = (key: string, startsAt: string, value: string, more: Partial<UsageSummaryRow> = {}): UsageSummaryRow => ({
  key, starts_at: startsAt, value_usd: value, sessions: 0, session_ms: 0, requests: 0, ...more,
});

const answer = (rows: UsageSummaryRow[]): UsageSummary => ({
  group: 'deployment', period: 'day', from: '2026-11-01T00:00:00Z', to: '2026-11-08T00:00:00Z', rows,
});

const shown = (): State => step(spec, initial(spec, props).state, { _tag: 'Clock', now }, props).state;

describe('the range', () => {
  it('reads the clock before asking, then shows the last seven days by deployment, by day', () => {
    const start = initial(spec, props);
    expect(requests(start.commands)).toEqual([]);
    expect(subscriptionsFor(spec, start.state, props)).toHaveLength(1);

    const asked = step(spec, start.state, { _tag: 'Clock', now }, props);
    expect(asked.state.query).toEqual(week);
    expect(requests(asked.commands)).toEqual([
      expect.objectContaining({
        url: summaryUrl('group=deployment&period=day&from=2026-11-01T00%3A00%3A00Z&to=2026-11-08T00%3A00%3A00Z'),
        method: 'GET',
        headers: { Authorization: 'Bearer tok' },
      }),
    ]);
    expect(subscriptionsFor(spec, asked.state, props)).toEqual([]);
    const later = step(spec, asked.state, { _tag: 'Clock', now: now + 86_400_000 }, props);
    expect(later.state).toEqual(asked.state);
    expect(later.commands).toEqual([]);
  });

  it('asks again whenever the operator changes it', () => {
    const byServer = step(spec, shown(), { _tag: 'Changed', change: { group: 'server' } }, props);
    expect(requests(byServer.commands)).toEqual([
      expect.objectContaining({ url: expect.stringContaining('group=server&period=day&from=2026-11-01') }),
    ]);
    const hourly = step(spec, byServer.state, { _tag: 'Changed', change: { period: 'hour' } }, props);
    expect(requests(hourly.commands)).toEqual([expect.objectContaining({ url: expect.stringContaining('group=server&period=hour') })]);
    const later = step(spec, hourly.state, { _tag: 'Changed', change: { to: '2026-11-30' } }, props);
    expect(requests(later.commands)).toEqual([
      expect.objectContaining({ url: expect.stringContaining('to=2026-12-01T00%3A00%3A00Z') }),
    ]);
  });

  it('asks nothing of a range that ends before it starts, and says so', () => {
    const backwards = step(spec, shown(), { _tag: 'Changed', change: { from: '2026-11-09' } }, props);
    expect(backwards.commands).toEqual([]);
    expect(backwards.state.error).toBe('The range ends before it starts.');
  });

  it('ignores an answer to a question no longer asked', () => {
    const s = step(spec, shown(), { _tag: 'Changed', change: { group: 'server' } }, props).state;
    expect(step(spec, s, { _tag: 'Summarized', query: week, summary: answer([]) }, props).state).toEqual(s);
    expect(step(spec, s, { _tag: 'SummaryFailed', query: week, reason: 'no', status: 400 }, props).state).toEqual(s);
  });

  it("shows fleet control's reason when it refuses, and tells the shell of a token it no longer knows", () => {
    const refused = step(spec, shown(), { _tag: 'SummaryFailed', query: week, reason: 'a summary by hour reaches at most 31 days', status: 400 }, props);
    expect(refused.state.error).toBe('a summary by hour reaches at most 31 days');
    expect(outputsIn(refused.commands, FleetUsage)).toEqual([]);
    const gone = step(spec, shown(), { _tag: 'SummaryFailed', query: week, reason: 'Fleet control does not know this token.', status: 401 }, props);
    expect(outputsIn(gone.commands, FleetUsage)).toEqual([{ _tag: 'Unauthorized' }]);
  });

  it('keeps the answer to the question it asked', () => {
    const s = step(spec, shown(), { _tag: 'Summarized', query: week, summary: answer([row('chat', '2026-11-07T00:00:00Z', '1.5')]) }, props).state;
    expect(s.summary?.rows).toHaveLength(1);
    expect(s.busy).toBe(false);
  });
});

describe('totals over the range', () => {
  it('sums each key exactly, in key order', () => {
    expect(
      totals([
        row('live', '2026-11-06T00:00:00Z', '0.1', { sessions: 1, session_ms: 60000 }),
        row('chat', '2026-11-06T00:00:00Z', '0.000000000000000001', { requests: 3 }),
        row('live', '2026-11-07T00:00:00Z', '0.2', { sessions: 2, session_ms: 1000 }),
        row('chat', '2026-11-07T00:00:00Z', '2', { requests: 4 }),
      ]),
    ).toEqual([
      { key: 'chat', value_usd: '2.000000000000000001', sessions: 0, session_ms: 0, requests: 7 },
      { key: 'live', value_usd: '0.3', sessions: 3, session_ms: 61000, requests: 0 },
    ]);
  });

  it('says nothing was served as zero', () => {
    expect(totals([row('chat', '2026-11-07T00:00:00Z', '0')])).toEqual([
      { key: 'chat', value_usd: '0', sessions: 0, session_ms: 0, requests: 0 },
    ]);
  });
});

describe('a duration', () => {
  it('reads in the largest units that matter', () => {
    expect(duration(0)).toBe('0 s');
    expect(duration(12_400)).toBe('12 s');
    expect(duration(4 * 60_000 + 12_000)).toBe('4 min 12 s');
    expect(duration(2 * 3_600_000 + 5 * 60_000 + 59_000)).toBe('2 h 05 min');
  });
});

describe('the export', () => {
  it('is named for what it holds, through the last day it covers', () => {
    expect(csvName({ ...answer([]), group: 'server', period: 'hour' })).toBe('usage-by-server-by-hour-2026-11-01-to-2026-11-07.csv');
  });

  it('is a CSV file of the rows, one a line', () => {
    const summary = answer([row('chat', '2026-11-07T00:00:00Z', '1.5', { requests: 750 }), row('live', '2026-11-07T00:00:00Z', '0.25', { sessions: 1, session_ms: 600000 })]);
    expect(csv(summary)).toBe(
      'starts_at,deployment,value_usd,sessions,session_ms,requests\r\n' +
        '2026-11-07T00:00:00Z,chat,1.5,0,0,750\r\n' +
        '2026-11-07T00:00:00Z,live,0.25,1,600000,0\r\n',
    );
  });
});
