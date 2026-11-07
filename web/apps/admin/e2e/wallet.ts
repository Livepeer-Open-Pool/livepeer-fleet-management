// A wallet for the browser tests, made from a private key: its address, and
// personal_sign (EIP-191) signatures, as a browser wallet makes them. It
// signs in to a region and applies there, as the member site will.
import { secp256k1 } from '@noble/curves/secp256k1.js';
import { keccak_256 } from '@noble/hashes/sha3.js';
import { bytesToHex, hexToBytes, utf8ToBytes } from '@noble/hashes/utils.js';

export class Wallet {
  readonly address: string;
  readonly #key: Uint8Array;

  constructor(privateKeyHex: string) {
    this.#key = hexToBytes(privateKeyHex.replace(/^0x/, ''));
    const point = secp256k1.getPublicKey(this.#key, false).slice(1);
    this.address = checksum(bytesToHex(keccak_256(point).slice(-20)));
  }

  /** The signature personal_sign makes: r, s and v (27 or 28), in hex. */
  sign(message: string): string {
    const text = utf8ToBytes(message);
    const digest = keccak_256(new Uint8Array([...utf8ToBytes(`\x19Ethereum Signed Message:\n${String(text.length)}`), ...text]));
    const signature = secp256k1.sign(digest, this.#key, { prehash: false, format: 'recovered' });
    // noble puts the recovery byte first; Ethereum puts it last, plus 27.
    return `0x${bytesToHex(signature.slice(1))}${(signature[0]! + 27).toString(16)}`;
  }
}

/** The address in EIP-55's mixed-case form. */
function checksum(lower: string): string {
  const hash = bytesToHex(keccak_256(utf8ToBytes(lower)));
  return `0x${[...lower].map((c, i) => (Number.parseInt(hash[i]!, 16) >= 8 ? c.toUpperCase() : c)).join('')}`;
}
