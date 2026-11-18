// What a web app does about its own errors: it tells its service, which logs
// them where the operator already reads. An error in a page was otherwise
// seen only by whoever had the browser's console open.
//
// A report says which app, which page, and the error's message and stack. It
// never holds a token or an address's query, and it is cut to its contract's
// lengths here, so the service that takes it without a token can refuse
// anything longer.
import type { ClientError } from '@lfm/contracts';

export type App = ClientError['app'];

const oneLine = (text: string): string => text.replace(/\s+/g, ' ').trim();

const text = (value: unknown): string => (typeof value === 'string' ? value : '');

/** An object's field, whatever the object is. */
const field = (of: unknown, name: string): unknown =>
  typeof of === 'object' && of !== null ? (of as Record<string, unknown>)[name] : undefined;

/** What was thrown, as a message. */
function messageOf(thrown: unknown): string {
  const message = text(field(thrown, 'message'));
  if (message !== '') {
    return message;
  }
  return typeof thrown === 'string' || typeof thrown === 'number' ? String(thrown) : '';
}

/** A page's path alone: no query, no fragment, and no longer than a path is. */
function pathOf(page: string): string {
  const path = /^\/[^?#\s]*/.exec(page)?.[0] ?? '/';
  return path.slice(0, 201);
}

/**
 * The report of an error on a page of app. thrown is whatever reached the
 * window: an Error, the GyralError Gyral makes of a failure it caught in a
 * component, or anything else; fallback is the browser's own message, for a
 * script whose error it may not show.
 */
export function toReport(app: App, page: string, thrown: unknown, fallback = ''): ClientError {
  // Gyral names the component and what it was doing, and keeps what was thrown as the cause.
  const gyral = field(thrown, 'name') === 'GyralError';
  const cause = gyral && field(thrown, 'cause') !== undefined ? field(thrown, 'cause') : thrown;
  const component = gyral ? text(field(thrown, 'component')) : '';
  const phase = gyral ? text(field(thrown, 'phase')) : '';
  const message = oneLine(messageOf(cause) || messageOf(thrown) || fallback).slice(0, 300);
  return {
    app,
    page: pathOf(page),
    message: message === '' ? 'An error with no message' : message,
    stack: (text(field(cause, 'stack')) || text(field(thrown, 'stack'))).slice(0, 1000),
    component: /^[a-z0-9-]{0,64}$/.test(component) ? component : '',
    phase: /^[a-z-]{0,32}$/.test(phase) ? phase : '',
  };
}

export interface Options {
  readonly app: App;
  /** The path of the page now, such as location.pathname. */
  readonly page: () => string;
  /** Where the app's service takes reports; undefined while the app does not know. */
  readonly endpoint: () => Promise<string | undefined>;
  /** Sends a report without waiting for an answer, as navigator.sendBeacon does. */
  readonly send: (url: string, body: string) => void;
  /** The most reports one load of the page sends; 10 unless given. */
  readonly limit?: number;
}

/**
 * Reports every error that reaches target, a window: uncaught errors, the
 * failures Gyral catches and reports there, and promises nobody caught. An
 * error is reported once, and a page that fails in a loop stops at the limit.
 * Reporting never throws: a report that cannot be made or sent is dropped.
 */
export function watchErrors(target: EventTarget, o: Options): void {
  const seen = new Set<string>();
  const limit = o.limit ?? 10;
  const report = (thrown: unknown, fallback: string): void => {
    try {
      const r = toReport(o.app, o.page(), thrown, fallback);
      const key = `${r.message}\n${r.stack}`;
      if (seen.has(key) || seen.size >= limit) {
        return;
      }
      seen.add(key);
      void o.endpoint().then(
        (url) => {
          if (url !== undefined) {
            try {
              o.send(url, JSON.stringify(r));
            } catch {
              // Dropped: the page goes on.
            }
          }
        },
        () => undefined,
      );
    } catch {
      // Dropped: reporting an error must not be one.
    }
  };
  target.addEventListener('error', (event) => {
    report(field(event, 'error'), text(field(event, 'message')));
  });
  target.addEventListener('unhandledrejection', (event) => {
    report(field(event, 'reason'), 'A promise was rejected and not caught');
  });
}

/** A service's address for reports: its API's origin and the path it takes them at. */
function at(api: unknown, path: string): string | undefined {
  return typeof api === 'string' && /^https?:\/\/[^\s]+$/.test(api) ? api.replace(/\/+$/, '') + path : undefined;
}

/** The console reports to the fleet control its /config.json names. */
export const toFleetControl = (config: unknown): string | undefined => at(field(config, 'api'), '/v1/client-errors');

/**
 * A site of the pool's reports to its first region's pool: any region's
 * operator log will do, and the first is the one every page asks first.
 */
export function toFirstRegion(config: unknown): string | undefined {
  const regions = field(config, 'regions');
  return Array.isArray(regions) ? at(field(regions[0], 'api'), '/v1/public/client-errors') : undefined;
}

/**
 * Where reports go, read once from the site's config, which pick finds the
 * service in; nowhere when the config cannot be read. load reads
 * /config.json at the site's root unless given.
 */
export function endpointFrom(
  pick: (config: unknown) => string | undefined,
  load: () => Promise<unknown> = () => fetch('/config.json').then((res) => res.json() as Promise<unknown>),
): () => Promise<string | undefined> {
  let found: Promise<string | undefined> | undefined;
  return () => (found ??= load().then(pick, () => undefined));
}

/**
 * Starts reporting a page's errors, in a browser; elsewhere, such as where
 * the public site is rendered, it does nothing. An app's entry calls it
 * before anything else.
 */
export function reportErrors(app: App, pick: (config: unknown) => string | undefined): void {
  if (typeof window === 'undefined') {
    return;
  }
  watchErrors(window, {
    app,
    page: () => location.pathname,
    endpoint: endpointFrom(pick),
    // A string is sent as text/plain, which a browser sends to another origin without asking first.
    send: (url, body) => {
      navigator.sendBeacon(url, body);
    },
  });
}
