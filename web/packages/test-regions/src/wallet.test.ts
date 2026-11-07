import { describe, expect, it } from 'vitest';
import { hexToBytes } from '@noble/hashes/utils.js';
import { ALICE_KEY } from './stack.ts';
import { Wallet } from './wallet.ts';

describe('the tests’ wallet', () => {
  it('has the address of anvil’s first test key, in EIP-55 form', () => {
    expect(new Wallet(ALICE_KEY).address).toBe('0xf39Fd6e51aad88F6F4ce6aB8827279cffFb92266');
  });

  it('signs as personal_sign does: r, s and v of 27 or 28', () => {
    expect(new Wallet(ALICE_KEY).sign('hello')).toMatch(/^0x[0-9a-f]{128}(1b|1c)$/);
  });

  // The scrypt test vector of the Web3 Secret Storage Definition, which geth's keystore reads.
  it('keeps its key in a keystore, as the specification’s test vector does', () => {
    const wallet = new Wallet('7a28b5ba57c53603b0b07b56bba752f7784bf506fa95edc395f5cf6c7514fe9d');
    const kept = JSON.parse(
      wallet.keystore('testpassword', {
        salt: hexToBytes('ab0c7876052600dd703518d6fc3fe8984592145b591fc8fb5c6d43190334ba19'),
        iv: hexToBytes('83dbcc02d8ccb40e466191a123791e0e'),
        n: 262144,
        r: 1,
        p: 8,
      }),
    ) as { version: number; crypto: Record<string, unknown> };
    expect(kept.version).toBe(3);
    expect(kept.crypto).toEqual({
      cipher: 'aes-128-ctr',
      cipherparams: { iv: '83dbcc02d8ccb40e466191a123791e0e' },
      ciphertext: 'd172bf743a674da9cdad04534d56926ef8358534d458fffccd4e6ad2fbde479c',
      kdf: 'scrypt',
      kdfparams: { dklen: 32, n: 262144, p: 8, r: 1, salt: 'ab0c7876052600dd703518d6fc3fe8984592145b591fc8fb5c6d43190334ba19' },
      mac: '2103ac29920d71da29f15d75b4a16dbe95cfd7ff8faea1056c33131d846e3097',
    });
  });
});
