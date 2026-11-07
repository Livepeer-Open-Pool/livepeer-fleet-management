// A wallet for the browser tests, made from a private key: its address, and
// personal_sign (EIP-191) signatures, as a browser wallet makes them. It
// signs in to a region and applies there, as the member site will, and it
// keeps its key in a keystore, for a pool whose payout wallet it is.
import { createCipheriv, randomBytes, randomUUID } from 'node:crypto';
import { secp256k1 } from '@noble/curves/secp256k1.js';
import { scrypt } from '@noble/hashes/scrypt.js';
import { keccak_256 } from '@noble/hashes/sha3.js';
import { bytesToHex, hexToBytes, utf8ToBytes } from '@noble/hashes/utils.js';

/** How a keystore derives its key from the password: scrypt's salt and costs, and the cipher's IV. */
export interface KeystoreParams {
  readonly salt: Uint8Array;
  readonly iv: Uint8Array;
  readonly n: number;
  readonly r: number;
  readonly p: number;
}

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

  /**
   * The key in a Web3 Secret Storage keystore (version 3), encrypted with the
   * password as geth keeps it; by default with geth's light scrypt costs.
   */
  keystore(password: string, params: KeystoreParams = { salt: randomBytes(32), iv: randomBytes(16), n: 4096, r: 8, p: 6 }): string {
    const { salt, iv, n, r, p } = params;
    // noble's scrypt, since OpenSSL's refuses costs geth takes, such as the specification's own.
    const derived = scrypt(password, salt, { N: n, r, p, dkLen: 32 });
    const cipher = createCipheriv('aes-128-ctr', derived.subarray(0, 16), iv);
    const ciphertext = new Uint8Array([...cipher.update(this.#key), ...cipher.final()]);
    const mac = keccak_256(new Uint8Array([...derived.subarray(16, 32), ...ciphertext]));
    return JSON.stringify({
      address: this.address.slice(2).toLowerCase(),
      crypto: {
        cipher: 'aes-128-ctr',
        ciphertext: bytesToHex(ciphertext),
        cipherparams: { iv: bytesToHex(iv) },
        kdf: 'scrypt',
        kdfparams: { dklen: 32, n, p, r, salt: bytesToHex(salt) },
        mac: bytesToHex(mac),
      },
      id: randomUUID(),
      version: 3,
    });
  }
}

/** The address in EIP-55's mixed-case form. */
function checksum(lower: string): string {
  const hash = bytesToHex(keccak_256(utf8ToBytes(lower)));
  return `0x${[...lower].map((c, i) => (Number.parseInt(hash[i]!, 16) >= 8 ? c.toUpperCase() : c)).join('')}`;
}
