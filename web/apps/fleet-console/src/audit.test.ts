import { http } from '@gyral/http';
import { initial, inputsFor, outputsIn, step } from '@gyral/testing';
import type { AuditEntry } from '@lfm/contracts';
import { describe, expect, it } from 'vitest';
import { FleetAudit } from './audit.ts';

const spec = FleetAudit.spec;
const api = 'https://fleet.example.com';
const props = { session: { api, token: 'tok' } };
const requests = (commands: Parameters<typeof inputsFor>[0]) => inputsFor(commands, http);
const entry = (seq: number): AuditEntry => ({
  seq, at: '2026-11-18T10:00:00Z', actor: 'alice', action: 'server.retire', subject: `gpu-${String(seq)}`, detail: '',
});

describe('the audit log', () => {
  it('asks for the newest changes', () => {
    expect(requests(initial(spec, props).commands)).toEqual([
      expect.objectContaining({ url: `${api}/v1/audit?limit=50`, method: 'GET', headers: { Authorization: 'Bearer tok' } }),
    ]);
  });

  it('shows a page, and adds the older ones to it when asked', () => {
    const first = step(spec, initial(spec, props).state, { _tag: 'Listed', entries: [entry(9), entry(8)], next: 8, older: false }, props).state;
    expect(first.entries?.map((e) => e.seq)).toEqual([9, 8]);
    const asking = step(spec, first, { _tag: 'Older' }, props);
    expect(asking.state.busy).toBe(true);
    expect(requests(asking.commands)).toEqual([expect.objectContaining({ url: `${api}/v1/audit?limit=50&before=8` })]);
    expect(step(spec, asking.state, { _tag: 'Older' }, props).commands).toEqual([]);
    const more = step(spec, asking.state, { _tag: 'Listed', entries: [entry(7)], next: 0, older: true }, props).state;
    expect(more.entries?.map((e) => e.seq)).toEqual([9, 8, 7]);
    expect(more.next).toBe(0);
    expect(step(spec, more, { _tag: 'Older' }, props).commands).toEqual([]);
  });

  it('starts from the newest again when refreshed', () => {
    let s = step(spec, initial(spec, props).state, { _tag: 'Listed', entries: [entry(9), entry(8)], next: 8, older: false }, props).state;
    s = step(spec, s, { _tag: 'Listed', entries: [entry(7)], next: 0, older: true }, props).state;
    const refreshing = step(spec, s, { _tag: 'Refresh' }, props);
    expect(requests(refreshing.commands)).toEqual([expect.objectContaining({ url: `${api}/v1/audit?limit=50` })]);
    const fresh = step(spec, refreshing.state, { _tag: 'Listed', entries: [entry(10), entry(9)], next: 9, older: false }, props).state;
    expect(fresh.entries?.map((e) => e.seq)).toEqual([10, 9]);
  });

  it('says why fleet control gave none, and tells the shell of a token it no longer knows', () => {
    const failed = step(spec, initial(spec, props).state, { _tag: 'ListFailed', reason: 'Fleet control could not be reached.', status: 0 }, props);
    expect(failed.state.error).toBe('Fleet control could not be reached.');
    expect(outputsIn(failed.commands, FleetAudit)).toEqual([]);
    const out = step(spec, initial(spec, props).state, { _tag: 'ListFailed', reason: 'Fleet control does not know this token.', status: 401 }, props);
    expect(outputsIn(out.commands, FleetAudit)).toEqual([{ _tag: 'Unauthorized' }]);
  });
});
