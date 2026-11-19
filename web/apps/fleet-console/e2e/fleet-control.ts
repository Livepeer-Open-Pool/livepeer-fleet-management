// Starts a fleet control of its own for the browser tests: built from this
// checkout, with an empty database and the tests' tokens in a fresh
// directory, allowing the console's origin, and keeping a copy of its log. Playwright runs it as a web
// server and stops it when the tests end; the directory goes with it.
import { execFileSync, spawn } from 'node:child_process';
import { appendFileSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { API_TOKEN, CONSOLE_ORIGIN, CONTROL_LISTEN, CONTROL_LOG, RELAY_TOKEN } from './stack.ts';

const fleet = new URL('../../../../fleet/', import.meta.url).pathname;
const dir = mkdtempSync(join(tmpdir(), 'fleet-console-e2e-'));
const file = (name: string, content: string): string => {
  const path = join(dir, name);
  writeFileSync(path, content, { mode: 0o600 });
  return path;
};

const binary = join(dir, 'fleet-control');
execFileSync('go', ['build', '-o', binary, './cmd/fleet-control'], { cwd: fleet, stdio: 'inherit' });

const config = file(
  'control.json',
  JSON.stringify({
    listen: CONTROL_LISTEN,
    database: join(dir, 'fleet.sqlite'),
    api_token_file: file('api_token', API_TOKEN),
    relay_token_file: file('relay_token', RELAY_TOKEN),
    signing_key_file: join(dir, 'signing.key'),
    console_origins: [CONSOLE_ORIGIN],
    agent: { image: 'registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.0', relay_url: 'wss://relay.example/tunnel' },
  }),
);

// Its log goes where it would, and into a file a test reads.
writeFileSync(CONTROL_LOG, '');
const control = spawn(binary, ['-config', config], { stdio: ['ignore', 'pipe', 'inherit'] });
control.stdout.on('data', (chunk: Buffer) => {
  process.stdout.write(chunk);
  appendFileSync(CONTROL_LOG, chunk);
});
const stop = (): void => {
  control.kill('SIGTERM');
};
process.on('SIGTERM', stop);
process.on('SIGINT', stop);
control.on('exit', (code) => {
  rmSync(dir, { recursive: true, force: true });
  process.exit(code ?? 0);
});
