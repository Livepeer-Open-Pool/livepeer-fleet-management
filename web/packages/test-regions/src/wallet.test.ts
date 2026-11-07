import { describe, expect, it } from 'vitest';
import { ALICE_KEY } from './stack.ts';
import { Wallet } from './wallet.ts';

describe('the tests’ wallet', () => {
  it('has the address of anvil’s first test key, in EIP-55 form', () => {
    expect(new Wallet(ALICE_KEY).address).toBe('0xf39Fd6e51aad88F6F4ce6aB8827279cffFb92266');
  });

  it('signs as personal_sign does: r, s and v of 27 or 28', () => {
    expect(new Wallet(ALICE_KEY).sign('hello')).toMatch(/^0x[0-9a-f]{128}(1b|1c)$/);
  });
});
