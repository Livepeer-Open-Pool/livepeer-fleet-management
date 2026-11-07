import { describe, expect, it } from 'vitest';
import { checksummed, signInMessage, toHex } from './siwe.ts';

describe('the Sign-In with Ethereum message the site asks a wallet to sign', () => {
  it('names the site, the address in EIP-55 form, the chain, the nonce and the time', () => {
    expect(
      signInMessage({
        host: 'members.open-pool.com', origin: 'https://members.open-pool.com', address: '0xf39fd6e51aad88f6f4ce6ab8827279cfffb92266',
        chainId: 42161, nonce: '8f14e45fceea167a5a36dedd4bea2543', issuedAt: new Date('2026-11-07T12:00:00.123Z'),
      }),
    ).toBe(
      [
        'members.open-pool.com wants you to sign in with your Ethereum account:',
        '0xf39Fd6e51aad88F6F4ce6aB8827279cffFb92266',
        '',
        'Sign in to Open Pool.',
        '',
        'URI: https://members.open-pool.com',
        'Version: 1',
        'Chain ID: 42161',
        'Nonce: 8f14e45fceea167a5a36dedd4bea2543',
        'Issued At: 2026-11-07T12:00:00Z',
      ].join('\n'),
    );
  });
});

describe('addresses and text for a wallet', () => {
  it('writes an address in EIP-55’s mixed case', () => {
    expect(checksummed('0x5aaeb6053f3e94c9b9a09f33669435e7ef1beaed')).toBe('0x5aAeb6053F3E94C9b9A09f33669435E7Ef1BeAed');
    expect(checksummed('0xFB6916095CA1DF60BB79CE92CE3EA74C37C5D359')).toBe('0xfB6916095ca1df60bB79Ce92cE3Ea74c37c5d359');
  });

  it('hands personal_sign its text as UTF-8 hex', () => {
    expect(toHex('Hé')).toBe('0x48c3a9');
  });
});
