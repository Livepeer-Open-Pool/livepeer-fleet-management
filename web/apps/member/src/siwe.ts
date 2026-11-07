// What the site hands a browser wallet to sign: a Sign-In with Ethereum
// message (EIP-4361) addressed to this site, for the pool to check, and any
// text as the UTF-8 hex personal_sign takes.
import { keccak_256 } from '@noble/hashes/sha3.js';
import { bytesToHex, utf8ToBytes } from '@noble/hashes/utils.js';

export interface SignIn {
  readonly host: string; // the site's host, as the pool's sign_in.domains lists it
  readonly origin: string;
  readonly address: string;
  readonly chainId: number;
  readonly nonce: string;
  readonly issuedAt: Date;
}

/** The message, as the pool reads it: every field it checks, on its own line. */
export const signInMessage = (s: SignIn): string =>
  [
    `${s.host} wants you to sign in with your Ethereum account:`,
    checksummed(s.address),
    '',
    'Sign in to Open Pool.',
    '',
    `URI: ${s.origin}`,
    'Version: 1',
    `Chain ID: ${String(s.chainId)}`,
    `Nonce: ${s.nonce}`,
    `Issued At: ${s.issuedAt.toISOString().replace(/\.\d+Z$/, 'Z')}`,
  ].join('\n');

/** An address in EIP-55's mixed case, which EIP-4361 asks for; wallets often give it in lower case. */
export function checksummed(address: string): string {
  const lower = address.toLowerCase().replace(/^0x/, '');
  const hash = bytesToHex(keccak_256(utf8ToBytes(lower)));
  return `0x${[...lower].map((c, i) => (Number.parseInt(hash[i]!, 16) >= 8 ? c.toUpperCase() : c)).join('')}`;
}

/** Text as personal_sign takes it: its UTF-8 bytes in hex. */
export const toHex = (text: string): string => `0x${bytesToHex(utf8ToBytes(text))}`;
