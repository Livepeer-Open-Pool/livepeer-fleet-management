import { ClientError } from '@lfm/contracts';
import { describe, expect, it } from 'vitest';
import { endpointFrom, toFleetControl, toFirstRegion, toReport, watchErrors } from './index.ts';

/** An error as Gyral reports one it caught in a component. */
function gyralError(cause: unknown): Error {
  return Object.assign(new Error('fleet-deployments failed in view'), { name: 'GyralError', component: 'fleet-deployments', phase: 'view', cause });
}

describe('a report', () => {
  it('holds the app, the page, and the error’s message and stack', () => {
    const boom = new TypeError('x is undefined');
    const report = toReport('fleet-console', '/deployments', boom);
    expect(report).toEqual({ app: 'fleet-console', page: '/deployments', message: 'x is undefined', stack: boom.stack?.slice(0, 1000), component: '', phase: '' });
    expect(ClientError.safeParse(report).success).toBe(true);
  });

  it('names the component and what it was doing when Gyral caught the error, with what was thrown', () => {
    const cause = new RangeError('no such instance');
    expect(toReport('admin', '/fleet/servers', gyralError(cause))).toEqual({
      app: 'admin', page: '/fleet/servers', message: 'no such instance', stack: cause.stack?.slice(0, 1000), component: 'fleet-deployments', phase: 'view',
    });
    // What was thrown may be anything.
    expect(toReport('admin', '/', gyralError('just a string'))).toMatchObject({ message: 'just a string', component: 'fleet-deployments' });
  });

  it('never carries a page’s query or fragment, where a sign-in link keeps its code', () => {
    expect(toReport('member', '/sign-in?code=123456#top', new Error('boom')).page).toBe('/sign-in');
    expect(toReport('member', 'not a path', new Error('boom')).page).toBe('/');
    expect(toReport('member', `/${'a'.repeat(400)}`, new Error('boom')).page).toHaveLength(201);
  });

  it('always holds to its contract, whatever was thrown', () => {
    const long = new Error(`${'m'.repeat(400)}\nsecond line`);
    long.stack = 's'.repeat(5000);
    for (const thrown of [long, undefined, null, 42, { message: 7 }, new Error(''), gyralError(Object.assign(new Error('x'), { component: 'Not A Tag' }))]) {
      const report = toReport('public', '/', thrown);
      expect(ClientError.safeParse(report).error).toBeUndefined();
    }
    expect(toReport('public', '/', long).message).toBe(`${'m'.repeat(300)}`);
    expect(toReport('public', '/', long).stack).toHaveLength(1000);
    expect(toReport('public', '/', undefined).message).toBe('An error with no message');
    expect(toReport('public', '/', Object.assign(new Error('x'), { name: 'GyralError', component: 'Not A Tag', phase: 'VIEW' }))).toMatchObject({ component: '', phase: '' });
  });
});

describe('watching a page', () => {
  /** A page, and what it sent where. */
  function page(endpoint: () => Promise<string | undefined> = () => Promise.resolve('https://fleet.example.com/v1/client-errors'), limit?: number) {
    const target = new EventTarget();
    const sent: { url: string; report: unknown }[] = [];
    let path = '/deployments';
    watchErrors(target, {
      app: 'fleet-console', page: () => path, endpoint,
      send: (url, body) => sent.push({ url, report: JSON.parse(body) }),
      ...(limit === undefined ? {} : { limit }),
    });
    const fail = (error: unknown) => target.dispatchEvent(Object.assign(new Event('error'), { error, message: 'Script error.' }));
    const reject = (reason: unknown) => target.dispatchEvent(Object.assign(new Event('unhandledrejection'), { reason }));
    return { sent, fail, reject, goTo: (to: string) => (path = to), settled: () => new Promise((r) => setTimeout(r, 0)) };
  }

  it('reports an uncaught error and a promise nobody caught, each from the page it happened on', async () => {
    const p = page();
    p.fail(new Error('first'));
    p.goTo('/usage');
    p.reject(new Error('second'));
    await p.settled();
    expect(p.sent.map((s) => s.url)).toEqual(['https://fleet.example.com/v1/client-errors', 'https://fleet.example.com/v1/client-errors']);
    expect(p.sent.map((s) => s.report)).toEqual([
      expect.objectContaining({ page: '/deployments', message: 'first' }),
      expect.objectContaining({ page: '/usage', message: 'second' }),
    ]);
  });

  it('reports the message the browser gives when a script it may not read failed', async () => {
    const p = page();
    p.fail(undefined);
    await p.settled();
    expect(p.sent[0]?.report).toMatchObject({ message: 'Script error.' });
  });

  it('reports an error once, and only so many a page', async () => {
    const p = page(undefined, 3);
    const same = new Error('again and again');
    p.fail(same);
    p.fail(same);
    for (const n of [1, 2, 3, 4]) {
      p.fail(new Error(`error ${String(n)}`));
    }
    await p.settled();
    expect(p.sent.map((s) => (s.report as { message: string }).message)).toEqual(['again and again', 'error 1', 'error 2']);
  });

  it('drops a report it has nowhere to send, and never throws at the page', async () => {
    const nowhere = page(() => Promise.resolve(undefined));
    nowhere.fail(new Error('boom'));
    const broken = page(() => Promise.reject(new Error('config.json did not load')));
    broken.fail(new Error('boom'));
    const target = new EventTarget();
    watchErrors(target, {
      app: 'member', page: () => { throw new Error('no location'); }, endpoint: () => Promise.resolve('https://pool.example.com/v1/client-errors'),
      send: () => { throw new Error('the beacon was refused'); },
    });
    expect(() => target.dispatchEvent(Object.assign(new Event('error'), { error: new Error('boom') }))).not.toThrow();
    await nowhere.settled();
    expect(nowhere.sent).toEqual([]);
    expect(broken.sent).toEqual([]);
  });
});

describe('where reports go', () => {
  it('is fleet control, for the console', () => {
    expect(toFleetControl({ api: 'https://fleet.example.com/' })).toBe('https://fleet.example.com/v1/client-errors');
    expect(toFleetControl({ api: 'javascript:alert(1)' })).toBeUndefined();
    expect(toFleetControl({ regions: [] })).toBeUndefined();
    expect(toFleetControl(null)).toBeUndefined();
  });

  it('is the first region’s pool, for the pool’s sites', () => {
    const config = { regions: [{ id: 'us-east', name: 'US East', api: 'https://us-east.pool.example.com' }, { id: 'eu-west', name: 'EU West', api: 'https://eu-west.pool.example.com' }] };
    expect(toFirstRegion(config)).toBe('https://us-east.pool.example.com/v1/public/client-errors');
    expect(toFirstRegion({ regions: [] })).toBeUndefined();
    expect(toFirstRegion({ api: 'https://fleet.example.com' })).toBeUndefined();
  });

  it('is read from the site’s config once, and is nowhere when the config cannot be read', async () => {
    let loads = 0;
    const endpoint = endpointFrom(toFleetControl, () => {
      loads++;
      return Promise.resolve({ api: 'https://fleet.example.com' });
    });
    expect(await endpoint()).toBe('https://fleet.example.com/v1/client-errors');
    expect(await endpoint()).toBe('https://fleet.example.com/v1/client-errors');
    expect(loads).toBe(1);
    expect(await endpointFrom(toFleetControl, () => Promise.reject(new Error('offline')))()).toBeUndefined();
  });
});
