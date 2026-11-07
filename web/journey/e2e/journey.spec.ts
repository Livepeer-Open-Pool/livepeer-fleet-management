// The member journey (docs/product-specs/member-journey.md) through both
// sites, against two regions built from the checkout and a dev chain. Alice
// applies on the member site, the operator approves her from the link the
// pool mailed, she takes her server's credential, her server and the
// operator's serve a week, and she is paid her share of what the node
// redeemed, once, though the pool crashes while her payment waits to be
// mined. Then the operator moves her server to another deployment. Her
// server's agent, the node and rotation are fleet/contracttest's: here a
// relay's usage report stands for them.
import { expect, test, type Browser, type Locator, type Page } from '@playwright/test';
import { Wallet, api } from '@lfm/test-regions';
import {
  ADMIN_ORIGIN, ALICE_KEY, ANVIL, HARNESS, MEMBER_ORIGIN, OPERATOR_EMAIL, PAYOUT_KEY, READER_TOKEN, asOperator, deliverUsage, lastMonday,
  poolURL, toFleet, TX_URL,
} from './stack.ts';

const alice = new Wallet(ALICE_KEY);
const payoutWallet = new Wallet(PAYOUT_KEY);

interface Mail {
  readonly to: readonly string[];
  readonly subject: string;
  readonly text: string;
}

/** The first message to arrive whose subject matches, once it has. */
async function mailed(subject: RegExp, after = 0): Promise<Mail> {
  for (let i = 0; i < 100; i++) {
    const found = ((await (await fetch(`${HARNESS}/mail`)).json()) as Mail[]).slice(after).find((m) => subject.test(m.subject));
    if (found !== undefined) {
      return found;
    }
    await new Promise((r) => setTimeout(r, 100));
  }
  throw new Error(`no mail came whose subject matches ${String(subject)}`);
}

const mailCount = async (): Promise<number> => ((await (await fetch(`${HARNESS}/mail`)).json()) as Mail[]).length;

/** The path of the link a message asks the operator to follow, on the admin site. */
function reviewLink(m: Mail): string {
  const link = new URL(/Review it: (\S+)/.exec(m.text)?.[1] ?? '');
  expect(link.origin).toBe(ADMIN_ORIGIN);
  return link.pathname + link.search;
}

/** Stops, kills or starts a region's pool, or starts it again ready to close last week. */
async function pool(region: string, action: 'kill' | 'start' | 'close-week'): Promise<void> {
  const res = await fetch(`${HARNESS}/regions/${region}/${action}`, { method: 'POST' });
  expect(res.status, `${action} ${region}`).toBe(204);
}

async function chain<T>(method: string, params: readonly unknown[] = []): Promise<T> {
  const res = await fetch(ANVIL, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ jsonrpc: '2.0', id: 1, method, params }),
  });
  return ((await res.json()) as { result: T }).result;
}

const balance = async (address: string): Promise<bigint> => BigInt(await chain<string>('eth_getBalance', [address, 'latest']));

/** A page on one site that fails the test on a script error, or a request the browser blocks for its policy or CORS. */
async function open(browser: Browser, origin: string, problems: string[]): Promise<Page> {
  const page = await (await browser.newContext({ baseURL: origin })).newPage();
  page.on('pageerror', (e) => problems.push(`${origin}: page error: ${e.message}`));
  page.on('console', (m) => {
    if (/Content Security Policy|CORS|Access-Control/i.test(m.text())) {
      problems.push(`${origin}: ${m.text()}`);
    }
  });
  return page;
}

/** Gives the page a browser wallet that holds the key, answering as a wallet extension does (EIP-1193). */
async function useWallet(page: Page, wallet: Wallet): Promise<void> {
  await page.exposeFunction('testWalletSign', (message: string) => wallet.sign(message));
  await page.addInitScript((address) => {
    const text = (hex: string): string =>
      new TextDecoder().decode(Uint8Array.from(hex.slice(2).match(/../g) ?? [], (b) => Number.parseInt(b, 16)));
    const sign = (window as unknown as { testWalletSign: (m: string) => Promise<string> }).testWalletSign;
    Object.defineProperty(window, 'ethereum', {
      value: {
        request: ({ method, params }: { method: string; params?: readonly string[] }) => {
          if (method === 'eth_requestAccounts') {
            return Promise.resolve([address.toLowerCase()]);
          }
          if (method === 'personal_sign') {
            return sign(text(params?.[0] ?? '0x'));
          }
          return Promise.reject(new Error(`the test wallet does not do ${method}`));
        },
      },
    });
  }, wallet.address);
}

const regionSection = (page: Page, name: string): Locator =>
  page.locator('section').filter({ has: page.getByRole('heading', { level: 2, name, exact: true }) });

interface PayoutLine {
  readonly member_id: string;
  readonly amount_wei: string;
  readonly payment: string;
  readonly tx_hash: string;
}

test('Alice applies, is approved, serves, is paid her share once though the pool crashes mid-send, and is moved', async ({ browser }) => {
  const problems: string[] = [];
  const member = await open(browser, MEMBER_ORIGIN, problems);
  const admin = await open(browser, ADMIN_ORIGIN, problems);
  const monday = lastMonday();
  const inLastWeek = (hours: number): string => new Date(Date.parse(`${monday}T00:00:00Z`) + hours * 3_600_000).toISOString();
  const startingBalance = await balance(alice.address);

  // 1. Apply: Alice signs in with her wallet, lists her server, and signs the terms in force.
  await useWallet(member, alice);
  await member.goto('/');
  await member.getByRole('button', { name: 'Sign in with your wallet' }).click();
  await expect(member.getByText(`Signed in as ${alice.address}`)).toBeVisible();
  await regionSection(member, 'US East').getByRole('link', { name: 'Apply to US East' }).click();
  await member.getByLabel('Display name').fill('Alice');
  const declared = member.getByRole('group', { name: 'Server 1' });
  await declared.getByLabel('Name for this server').fill('alice-4090s');
  await declared.getByLabel('GPU model').fill('NVIDIA RTX 4090');
  await declared.getByLabel('How many').fill('2');
  await member.getByLabel('I have read these terms and accept them').check();
  await member.getByRole('button', { name: 'Sign and send application' }).click();
  await expect(member.getByRole('status')).toContainText('You applied in US East as Alice, with 1 server.');

  // 2. Approval: the operator follows the link the pool mailed, signs in with a mailed code, and approves her to serve chat.
  await admin.goto(reviewLink(await mailed(/^Open Pool US East: application from Alice needs approval$/)));
  const before = await mailCount();
  await admin.getByLabel('Email').fill(OPERATOR_EMAIL);
  await admin.getByRole('button', { name: 'Email me a code' }).click();
  const code = /\b(\d{6})\b/.exec((await mailed(/^Your Open Pool sign-in code$/, before)).text)?.[1] ?? '';
  await admin.getByLabel('Code').fill(code);
  await admin.getByRole('button', { name: 'Sign in', exact: true }).click();
  const application = regionSection(admin, 'US East').getByRole('article').filter({ has: admin.getByRole('heading', { name: 'Alice', exact: true }) });
  await expect(application).toContainText('alice-4090s');
  await application.getByRole('checkbox', { name: /chat/ }).check();
  await application.getByRole('button', { name: 'Approve Alice' }).click();
  await expect(admin.getByRole('status')).toContainText('Approved Alice in US East.');

  // Her application keeps the terms she signed, and her signature over them.
  const { applications } = await asOperator<{ applications: { address: string; terms: { scope: string; version: number }[]; signature: string }[] }>(
    'us-east', 'GET', '/v1/applications?status=approved',
  );
  const hers = applications.find((a) => a.address === alice.address);
  expect(hers?.terms).toEqual([expect.objectContaining({ scope: 'global', version: 1 })]);
  expect(hers?.signature).toMatch(/^0x[0-9a-f]{130}$/);
  const { members } = await asOperator<{ members: { id: string; address: string }[] }>('us-east', 'GET', '/v1/members');
  const id = members.find((m) => m.address === alice.address)?.id ?? '';
  const server = `${id}-1`;
  const { deployments, owner_id } = await toFleet<{ deployments: string[]; owner_id: string }>('us-east', 'GET', `/v1/servers/${server}`);
  expect({ deployments, owner_id }).toEqual({ deployments: ['chat'], owner_id: `member:${id}` });

  // On her member page, the operator caps her server's chat at four sessions.
  await admin.goto(`/members/${id}?region=us-east`);
  await admin.getByRole('button', { name: 'Change what alice-4090s runs' }).click();
  const capping = admin.getByRole('dialog');
  await capping.getByRole('spinbutton', { name: 'Sessions alice-4090s’s chat takes' }).fill('4');
  await capping.getByRole('button', { name: 'Save what it runs' }).click();
  await expect(admin.getByRole('dialog')).toHaveCount(0);
  await expect(admin.getByRole('row', { name: /alice-4090s/ }).getByRole('cell').nth(1)).toHaveText('chat, at most 4 sessions');
  const capped = await toFleet<{ instances: { deployment_id: string; capacity: number }[] }>('us-east', 'GET', `/v1/servers/${server}`);
  expect(capped.instances.find((i) => i.deployment_id === 'chat')?.capacity).toBe(4);

  // 3. Install: her server's page shows its credential once, with the command that starts the fleet agent.
  await member.getByRole('link', { name: 'Servers', exact: true }).click();
  const card = regionSection(member, 'US East').getByRole('article').filter({ has: member.getByRole('heading', { name: 'alice-4090s' }) });
  await expect(card).toContainText('2 × NVIDIA RTX 4090');
  await card.getByRole('button', { name: 'Take a new credential' }).click();
  await member.getByRole('dialog').getByRole('button', { name: 'Replace the credential' }).click();
  const issued = member.getByRole('region', { name: 'The credential for alice-4090s' });
  await expect(issued).toContainText('This is shown once.');
  const credential = (await issued.locator('code.secret').textContent()) ?? '';
  await expect(issued.locator('code.command')).toContainText(`-e FLEET_CREDENTIAL=${credential} `);
  await issued.getByRole('button', { name: 'I have saved it' }).click();
  await expect(member.getByText(credential)).toHaveCount(0);

  // 4–5. Online, earning: a relay reports last week's usage, a fifth of its value served by Alice's server and the
  // rest by the operator's own; the node redeemed 0.5 ETH that week.
  await toFleet('us-east', 'POST', '/v1/servers', { id: 'ops-1', owner_id: 'operator', deployments: ['chat'] });
  const usage = (record: string, serverID: string, owner: string, requests: number, value: string) => ({
    record_id: record, kind: 'requests', relay_id: 'relay-1', server_id: serverID, deployment_id: 'chat', owner_id: owner, session_id: '',
    started_at: inLastWeek(24), ended_at: inLastWeek(25), duration_ms: 0, requests, price_usd: '0.001', price_unit: 'request', value_usd: value,
  });
  await deliverUsage('us-east', [usage('journey:alice:1', server, `member:${id}`, 100, '0.1'), usage('journey:ops:1', 'ops-1', 'operator', 400, '0.4')]);
  await api(poolURL('us-east'), 'POST', '/v1/redemptions', READER_TOKEN, {
    redemptions: [
      {
        ticket_id: `0x${'d4'.repeat(65)}`, node_id: 'us-east-1', face_value_wei: '500000000000000000', sender: `0x${'1'.repeat(40)}`,
        recipient: `0x${'2'.repeat(40)}`, tx_hash: `0x${'c'.repeat(64)}`, settled_at: inLastWeek(26),
      },
    ],
  });

  // 6. Payday: the week closes. Her payment is 0.5 ETH × 85% × 20% = 0.085 ETH, and waits for the operator.
  const mailedBefore = await mailCount();
  await pool('us-east', 'close-week');
  await member.getByRole('link', { name: 'Earnings', exact: true }).click();
  const week = regionSection(member, 'US East').getByRole('row', { name: new RegExp(monday) });
  await expect(async () => {
    await member.reload();
    await expect(week).toContainText('waiting for the operator’s approval', { timeout: 1_000 });
  }).toPass({ timeout: 60_000 });
  await expect(week).toContainText('$0.10');
  await expect(week).toContainText('0.085 ETH');

  // The operator follows the payout's mailed link and approves it.
  await admin.goto(reviewLink(await mailed(new RegExp(`^Open Pool US East: the payout for the week of ${monday} needs approval$`), mailedBefore)));
  await expect(admin.getByRole('heading', { level: 1 })).toHaveText(`The week of ${monday} in US East`);
  await expect(admin.getByText('Pays 1 member: 0.085 ETH.')).toBeVisible();
  await admin.getByRole('button', { name: 'Approve this payout' }).click();
  await expect(admin.getByRole('dialog')).toContainText('1 payment, 0.085 ETH in all, from US East’s payout wallet.');
  await admin.getByRole('dialog').getByRole('button', { name: 'Approve and pay' }).click();
  await expect(admin.getByText(/Approved \d{4}-\d{2}-\d{2} \d{2}:\d{2} UTC by ops@open-pool\.test\./)).toBeVisible();

  // The payout wallet sends her payment; the chain mines nothing yet.
  const line = async (): Promise<PayoutLine | undefined> =>
    (await asOperator<{ lines: PayoutLine[] }>('us-east', 'GET', `/v1/payouts/${monday}`)).lines.find((l) => l.member_id === id);
  await expect.poll(async () => (await line())?.payment, { timeout: 60_000 }).toBe('sending');
  const sent = (await line())?.tx_hash ?? '';
  expect(sent).toMatch(/^0x[0-9a-f]{64}$/);
  await member.reload();
  await expect(week).toContainText('approved, being sent');

  // The pool crashes with her payment unmined, and starts again. A pass finds no receipt and sends the kept
  // transaction again, never a new one.
  await pool('us-east', 'kill');
  await pool('us-east', 'start');
  await new Promise((r) => setTimeout(r, 12_000)); // the pool sends payouts every 10 s
  expect(await line()).toMatchObject({ payment: 'sending', tx_hash: sent });

  // The chain mines it: she is paid, once, in the transaction the pool kept.
  await chain('evm_mine');
  await expect.poll(async () => (await line())?.payment, { timeout: 60_000 }).toBe('paid');
  expect((await line())?.tx_hash).toBe(sent);
  await member.reload();
  await expect(week).toContainText(`paid in ${sent}`);
  // Both sites link it on US East's block explorer.
  const onExplorer = TX_URL.replace('{tx}', sent);
  await expect(week.getByRole('link', { name: sent })).toHaveAttribute('href', onExplorer);
  await admin.reload();
  await expect(admin.getByRole('row', { name: /Alice/ }).getByRole('link', { name: sent })).toHaveAttribute('href', onExplorer);
  expect((await chain<{ status: string }>('eth_getTransactionReceipt', [sent])).status).toBe('0x1');
  expect((await balance(alice.address)) - startingBalance).toBe(85_000_000_000_000_000n);
  expect(BigInt(await chain<string>('eth_getTransactionCount', [payoutWallet.address, 'latest']))).toBe(1n);

  // 7. Change: the operator moves her server from chat to image on her member page. Fleet control and the pool
  // both hold it, the audit log has it, and her servers page shows it.
  await admin.goto(`/members/${id}?region=us-east`);
  await admin.getByRole('button', { name: 'Change what alice-4090s runs' }).click();
  const choosing = admin.getByRole('dialog');
  await expect(choosing.getByRole('checkbox', { name: /^chat/ })).toBeChecked();
  await choosing.getByRole('checkbox', { name: /^chat/ }).uncheck();
  await choosing.getByRole('checkbox', { name: /^image/ }).check();
  await choosing.getByRole('button', { name: 'Save what it runs' }).click();
  await expect(admin.getByRole('dialog')).toHaveCount(0);
  await expect(admin.getByRole('row', { name: /alice-4090s/ }).getByRole('cell').nth(1)).toHaveText('image');
  expect((await toFleet<{ deployments: string[] }>('us-east', 'GET', `/v1/servers/${server}`)).deployments).toEqual(['image']);
  const { entries } = await asOperator<{ entries: { action: string; subject: string; detail: string }[] }>('us-east', 'GET', '/v1/audit');
  expect(entries[0]).toMatchObject({ action: 'member_server.deployments', subject: server, detail: 'image' });
  await member.getByRole('link', { name: 'Servers', exact: true }).click();
  await expect(card.getByRole('table', { name: 'What it runs' }).getByRole('row', { name: /image/ })).toBeVisible();

  expect(problems, 'what the browsers blocked or threw').toEqual([]);
});
