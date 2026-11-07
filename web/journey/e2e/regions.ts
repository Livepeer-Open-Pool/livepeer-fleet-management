// The journey's regions, which Playwright runs as a web server: the sites'
// harness (@lfm/test-regions/harness) with Alice left out, since she applies
// through the site, both sites let call the pools, and a dev chain in Docker
// that US East's payout wallet pays on.
import { execFileSync } from 'node:child_process';
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { Wallet } from '@lfm/test-regions';
import { serveRegions } from '@lfm/test-regions/harness';
import { ADMIN_ORIGIN, ANVIL, ANVIL_IMAGE, CHAIN_ID, MEMBER_ORIGIN, PAYOUT_KEY, STACK } from './stack.ts';

const chain = `lfm-journey-anvil-${String(process.pid)}`;
execFileSync('docker', [
  'run', '-d', '--rm', '--name', chain, '-p', `127.0.0.1:${new URL(ANVIL).port}:8545`, '--entrypoint', 'anvil', ANVIL_IMAGE,
  '--host', '0.0.0.0', '--port', '8545', '--chain-id', String(CHAIN_ID), '--no-mining',
], { stdio: ['ignore', 'ignore', 'inherit'] });

// The payout wallet's keystore and password, as the operator would keep them.
const dir = mkdtempSync(join(tmpdir(), 'journey-wallet-'));
const password = 'the payout wallet’s test password';
const keystoreFile = join(dir, 'keystore.json');
const passwordFile = join(dir, 'password');
writeFileSync(keystoreFile, new Wallet(PAYOUT_KEY).keystore(password), { mode: 0o600 });
writeFileSync(passwordFile, password, { mode: 0o600 });

process.on('exit', () => {
  rmSync(dir, { recursive: true, force: true });
  try {
    execFileSync('docker', ['rm', '-f', chain], { stdio: 'ignore' });
  } catch {
    // already gone
  }
});

for (let i = 0; ; i++) {
  try {
    const res = await fetch(ANVIL, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'eth_chainId', params: [] }),
    });
    if (res.ok) {
      break;
    }
  } catch {
    // not listening yet
  }
  if (i === 300) {
    throw new Error('anvil did not start');
  }
  await new Promise((r) => setTimeout(r, 100));
}

serveRegions(STACK, {
  logs: new URL('../test-results/regions/', import.meta.url).pathname,
  alice: false,
  origins: [ADMIN_ORIGIN, MEMBER_ORIGIN],
  pool: (r) =>
    r.id === 'us-east'
      ? { payouts: { rpc: ANVIL, chain_id: CHAIN_ID, keystore_file: keystoreFile, password_file: passwordFile, replace_after: '10m' } }
      : {},
});
