// A site's browser tests' two regions, each a pool and its own fleet
// control, built from this checkout, in a fresh directory. A site's tests run
// serveRegions as a Playwright web server, which stops it when the tests end;
// the directory goes with it.
//
// Before the tests start it seeds each region: deployments in fleet
// control, the global terms, and Alice applied and approved, with her usage
// and the node's redemptions last week, and whatever more the site's tests
// ask for. It then starts the pool again, ready to close last week, and is
// ready once that week's payout waits for the operator. It also serves the
// regions' mail API, keeping every message, and lets the tests stop, kill
// and start a region's pool, or start it again ready to close last week.
import { execFileSync, spawn, type ChildProcess } from 'node:child_process';
import { mkdirSync, mkdtempSync, openSync, rmSync, writeFileSync } from 'node:fs';
import { createServer, type IncomingMessage, type ServerResponse } from 'node:http';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { api, deployment, regionsClient } from './api.ts';
import {
  ALICE_KEY, CONTROL_TOKEN, OPERATOR_EMAIL, POOL_API_TOKEN, READER_TOKEN, RELAY_TOKEN, SESSION_SECRET, lastMonday, poolURL, type Stack,
  type TestRegion,
} from './stack.ts';
import { Wallet } from './wallet.ts';

export interface Options {
  /** Where each process's log goes: the site's test-results, so a failed run keeps them. */
  readonly logs: string;
  /**
   * More seeding in a region, before its pool starts again; what it answers
   * joins what the harness says it seeded there.
   */
  readonly more?: (region: TestRegion, client: ReturnType<typeof regionsClient>) => Promise<Readonly<Record<string, string>>>;
  /** Last of all in a region, once its week waits for the operator: given what was seeded there. */
  readonly after?: (region: TestRegion, seeded: Readonly<Record<string, string>>) => Promise<void>;
  /**
   * False leaves Alice out, and last week open: the regions hold deployments
   * and terms only, for a test in which she applies through the site.
   */
  readonly alice?: boolean;
  /** Every origin the pools let browsers call them from: the site's alone by default. */
  readonly origins?: readonly string[];
  /** More of a region's pool config, such as its payout wallet. */
  readonly pool?: (region: TestRegion) => Readonly<Record<string, unknown>>;
}

/** Builds, starts and seeds the stack's regions, and serves its harness until stopped. */
export function serveRegions(stack: Stack, options: Options): void {
  const root = new URL('../../../../', import.meta.url).pathname;
  const dir = mkdtempSync(join(tmpdir(), 'site-e2e-'));
  const { logs } = options;
  mkdirSync(logs, { recursive: true });
  const { apply, asOperator, deliverUsage, toFleet } = regionsClient(stack);

  const file = (name: string, content: string): string => {
    const path = join(dir, name);
    writeFileSync(path, content, { mode: 0o600 });
    return path;
  };

  const build = (module: string, cmd: string): string => {
    const binary = join(dir, cmd);
    execFileSync('go', ['build', '-o', binary, `./cmd/${cmd}`], { cwd: join(root, module), stdio: 'inherit' });
    return binary;
  };
  const controlBinary = build('fleet', 'fleet-control');
  const poolBinary = build('pool', 'pool');

  // The week before this one, from Monday 00:00 UTC: the pool counts from it.
  const counted = lastMonday();
  const inLastWeek = (hours: number): string => new Date(Date.parse(`${counted}T00:00:00Z`) + hours * 3_600_000).toISOString();

  const running = new Map<string, ChildProcess>();

  function start(name: string, binary: string, config: string): ChildProcess {
    const log = openSync(join(logs, `${name}.log`), 'a');
    const child = spawn(binary, ['-config', config], { stdio: ['ignore', log, log] });
    running.set(name, child);
    return child;
  }

  /** Stops a process, or with SIGKILL ends it at once, as a crash would. */
  async function stop(name: string, signal: 'SIGTERM' | 'SIGKILL' = 'SIGTERM'): Promise<void> {
    const child = running.get(name);
    running.delete(name);
    if (child === undefined || child.exitCode !== null) {
      return;
    }
    await new Promise<void>((done) => {
      child.once('exit', () => done());
      child.kill(signal);
    });
  }

  async function healthy(url: string): Promise<void> {
    for (let i = 0; i < 600; i++) {
      try {
        if ((await fetch(`${url}/healthz`)).ok) {
          return;
        }
      } catch {
        // not listening yet
      }
      await new Promise((r) => setTimeout(r, 50));
    }
    throw new Error(`${url} did not start`);
  }

  function startControl(r: TestRegion): Promise<void> {
    const config = file(
      `${r.id}-control.json`,
      JSON.stringify({
        listen: r.control,
        database: join(dir, `${r.id}-fleet.sqlite`),
        api_token_file: file('control_token', CONTROL_TOKEN),
        relay_token_file: file('relay_token', RELAY_TOKEN),
        signing_key_file: join(dir, `${r.id}-signing.key`),
        agent: { image: 'registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.0', relay_url: `wss://relay.${r.id}.example/tunnel` },
      }),
    );
    start(`${r.id}-control`, controlBinary, config);
    return healthy(`http://${r.control}`);
  }

  /** Writes the region's pool config: settleDelay keeps last week open, or lets it close. */
  function poolConfig(r: TestRegion, settleDelay: string): string {
    return file(
      `${r.id}-pool.json`,
      JSON.stringify({
        listen: r.pool,
        database: join(dir, `${r.id}-pool.sqlite`),
        control_api: `http://${r.control}`,
        control_token_file: file('control_token', CONTROL_TOKEN),
        reader_token_file: file('reader_token', READER_TOKEN),
        api_token_file: file('pool_api_token', POOL_API_TOKEN),
        counts_from: counted,
        poll_every: '1s',
        settle_delay: settleDelay,
        sign_in: { session_secret_file: file('session_secret', SESSION_SECRET), domains: [stack.signInHost], operator_email: OPERATOR_EMAIL },
        mail: { api: stack.harness, api_key_file: file('mail_key', 'e2e-mail-key'), from: 'Open Pool <pool@open-pool.test>' },
        people: { region: r.id, region_name: r.name, admin_site: stack.site },
        settings: { commission: '0.15', batches_need_approval: true },
        sites: { origins: options.origins ?? [stack.site] },
        ...options.pool?.(r),
      }),
    );
  }

  async function startPool(r: TestRegion): Promise<void> {
    start(`${r.id}-pool`, poolBinary, join(dir, `${r.id}-pool.json`));
    await healthy(poolURL(stack, r.id));
  }

  const alice = new Wallet(ALICE_KEY);
  const seeded: { operator?: unknown; regions: Record<string, Readonly<Record<string, string>>> } = { regions: {} };

  /** Seeds a region as the tests expect it, then starts its pool to close last week. */
  async function seed(r: TestRegion): Promise<void> {
    await startControl(r);
    await toFleet(r.id, 'PUT', '/v1/deployments/chat', deployment('chat'));
    await toFleet(r.id, 'PUT', '/v1/deployments/image', deployment('image', '2'));
    poolConfig(r, '200h');
    await startPool(r);
    await asOperator(r.id, 'POST', '/v1/terms', { scope: 'global', body: 'Open Pool terms.\n\nServe what you are assigned.' });
    if (options.alice === false) {
      seeded.regions[r.id] = { ...(await options.more?.(r, regionsClient(stack))) };
      await options.after?.(r, seeded.regions[r.id] ?? {});
      return;
    }
    const application = await apply(r.id, alice, 'Alice', [{ label: 'alice-big', gpus: [{ model: 'NVIDIA RTX 4090', count: 1 }] }]);
    await asOperator(r.id, 'POST', `/v1/applications/${application}/approve`, { servers: [{ deployments: ['chat'] }] });
    const { members } = await asOperator<{ members: { id: string; address: string }[] }>(r.id, 'GET', '/v1/members');
    const member_id = members.find((m) => m.address === alice.address)!.id;
    seeded.regions[r.id] = { alice: member_id, ...(await options.more?.(r, regionsClient(stack))) };
    // All of last week's usage is Alice's, so the week's 0.05 ETH less 15% is hers.
    await deliverUsage(r.id, [
      {
        record_id: `${r.id}:alice:1`, kind: 'requests', relay_id: 'relay-1', server_id: `${member_id}-1`, deployment_id: 'chat',
        owner_id: `member:${member_id}`, session_id: '', started_at: inLastWeek(24), ended_at: inLastWeek(25), duration_ms: 0,
        requests: 100, price_usd: '0.001', price_unit: 'request', value_usd: '0.1',
      },
    ]);
    await api(poolURL(stack, r.id), 'POST', '/v1/redemptions', READER_TOKEN, {
      redemptions: [
        {
          ticket_id: `0x${(r.id === 'us-east' ? 'a1' : 'b2').repeat(65)}`, node_id: `${r.id}-1`, face_value_wei: '50000000000000000',
          sender: `0x${'1'.repeat(40)}`, recipient: `0x${'2'.repeat(40)}`, tx_hash: `0x${'c'.repeat(64)}`, settled_at: inLastWeek(26),
        },
      ],
    });
    await closeWeek(r);
    for (let i = 0; i < 300; i++) {
      const { payouts } = await asOperator<{ payouts: { status: string }[] }>(r.id, 'GET', '/v1/payouts');
      if (payouts.some((p) => p.status === 'waiting')) {
        await options.after?.(r, seeded.regions[r.id] ?? {});
        return;
      }
      await new Promise((resolve) => setTimeout(resolve, 100));
    }
    throw new Error(`${r.id}: last week's payout never came to wait for the operator`);
  }

  /** Starts the region's pool again with a short settle delay, so last week closes. */
  async function closeWeek(r: TestRegion): Promise<void> {
    await stop(`${r.id}-pool`);
    poolConfig(r, '1s');
    await startPool(r);
  }

  // Every message the regions mail, newest last.
  const mail: { to: string[]; subject: string; text: string }[] = [];
  let ready = false;

  const body = async (req: IncomingMessage): Promise<string> => {
    let data = '';
    for await (const chunk of req) {
      data += String(chunk);
    }
    return data;
  };

  const answer = (res: ServerResponse, status: number, value?: unknown): void => {
    res.writeHead(status, value === undefined ? {} : { 'Content-Type': 'application/json' });
    res.end(value === undefined ? undefined : JSON.stringify(value));
  };

  const harness = createServer((req, res) => {
    void (async () => {
      const region = /^\/regions\/([a-z-]+)\/(stop|kill|start|close-week)$/.exec(req.url ?? '');
      if (req.method === 'POST' && req.url === '/emails') {
        mail.push(JSON.parse(await body(req)) as (typeof mail)[number]);
        return answer(res, 200, { id: String(mail.length) });
      }
      if (req.method === 'GET' && req.url === '/mail') {
        return answer(res, 200, mail);
      }
      if (req.method === 'GET' && req.url === '/seed') {
        return answer(res, 200, seeded);
      }
      if (req.method === 'GET' && req.url === '/healthz') {
        return answer(res, ready ? 200 : 503);
      }
      const r = stack.regions.find((x) => x.id === region?.[1]);
      if (req.method === 'POST' && r !== undefined) {
        const act = { stop: () => stop(`${r.id}-pool`), kill: () => stop(`${r.id}-pool`, 'SIGKILL'), start: () => startPool(r), 'close-week': () => closeWeek(r) };
        await act[region![2] as keyof typeof act]();
        return answer(res, 204);
      }
      answer(res, 404);
    })().catch((e: unknown) => answer(res, 500, { error: String(e) }));
  });

  const shutdown = (code: number): void => {
    harness.close();
    void Promise.all([...running.keys()].map((name) => stop(name))).then(() => {
      rmSync(dir, { recursive: true, force: true });
      process.exit(code);
    });
  };
  process.on('SIGTERM', () => shutdown(0));
  process.on('SIGINT', () => shutdown(0));

  /**
   * Signs the operator in through the last region, as the tests' shared
   * session. A region mails one code a minute, so the first region's code is
   * left for the test that signs in through the site.
   */
  async function signInOperator(): Promise<void> {
    const last = stack.regions[stack.regions.length - 1]!.id;
    const before = mail.length;
    await api(poolURL(stack, last), 'POST', '/v1/sign-in/operator/code', undefined, { email: OPERATOR_EMAIL });
    const code = /\b(\d{6})\b/.exec(mail.slice(before).find((m) => m.subject === 'Your Open Pool sign-in code')?.text ?? '')?.[1];
    seeded.operator = await api(poolURL(stack, last), 'POST', '/v1/sign-in/operator', undefined, { email: OPERATOR_EMAIL, code });
  }

  harness.listen(Number(new URL(stack.harness).port), '127.0.0.1', () => {
    Promise.all(stack.regions.map(seed))
      .then(signInOperator)
      .then(() => {
        ready = true;
      })
      .catch((e: unknown) => {
        console.error('seeding the regions failed:', e);
        shutdown(1);
      });
  });
}
