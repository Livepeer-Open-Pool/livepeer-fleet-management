import { http } from '@gyral/http';
import { initial, inputsFor, step } from '@gyral/testing';
import { describe, expect, it } from 'vitest';
import type { AuditEntry } from '@lfm/contracts';
import { PoolAudit, type Msg, type State } from './audit.ts';

const spec = PoolAudit.spec;
const props = { ctx: { regions: [{ id: 'us-east', name: 'US East', api: 'https://us-east.pool.example' }], token: 'tok' } };
const run = (s: State, m: Msg) => step(spec, s, m, props);
const requests = (commands: Parameters<typeof inputsFor>[0]) => inputsFor(commands, http);
const entry = (seq: number): AuditEntry => ({ seq, at: '2026-11-07T12:00:00Z', actor: 'api token', action: 'settings.change', subject: 'settings', detail: '' });

describe('the audit log, a page at a time', () => {
  it('asks each region for its newest page', () => {
    expect(requests(initial(spec, props).commands)).toEqual([expect.objectContaining({ url: 'https://us-east.pool.example/v1/audit?limit=100' })]);
  });

  it('asks for the page older than the last one, and adds it below', () => {
    const first = run(initial(spec, props).state, { _tag: 'Paged', region: 'us-east', page: { entries: [entry(9), entry(8)], next_before: 8 }, older: false });
    const asked = run(first.state, { _tag: 'Older', region: 'us-east' });
    expect(requests(asked.commands)).toEqual([expect.objectContaining({ url: 'https://us-east.pool.example/v1/audit?limit=100&before=8' })]);
    const second = run(asked.state, { _tag: 'Paged', region: 'us-east', page: { entries: [entry(7)], next_before: 0 }, older: true });
    expect(second.state.logs['us-east']).toEqual({ _tag: 'Answered', value: { entries: [entry(9), entry(8), entry(7)], before: 0 } });
    expect(run(second.state, { _tag: 'Older', region: 'us-east' }).commands).toEqual([]);
  });

  it('keeps what it shows when an older page fails, and says why', () => {
    const first = run(initial(spec, props).state, { _tag: 'Paged', region: 'us-east', page: { entries: [entry(9)], next_before: 9 }, older: false });
    const asked = run(first.state, { _tag: 'Older', region: 'us-east' }).state;
    const failed = run(asked, { _tag: 'PageFailed', region: 'us-east', older: true, reason: 'US East did not answer.', status: 0 });
    expect(failed.state.logs['us-east']).toEqual(first.state.logs['us-east']);
    expect(failed.state.errors).toEqual({ 'us-east': 'US East did not answer.' });
  });
});
