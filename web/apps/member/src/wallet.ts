// The browser's wallet as a driver: the interface a wallet extension
// injects (EIP-1193) at window.ethereum. It gives the member's account and
// signs text with personal_sign; the site never holds a key. Tests
// substitute it by name.
import { command, defineDriver, type Command } from '@gyral/core';
import { signInMessage, toHex } from './siwe.ts';

interface Ethereum {
  request(args: { readonly method: string; readonly params?: readonly unknown[] }): Promise<unknown>;
}

export type WalletInput =
  /** Asks for the account, writes the sign-in message for this site, and has the wallet sign it. */
  | { readonly _tag: 'SignIn'; readonly chainId: number; readonly nonce: string }
  /** Has the wallet sign this text, as this account. */
  | { readonly _tag: 'Sign'; readonly address: string; readonly message: string };

export interface Signed {
  readonly address: string;
  readonly message: string;
  readonly signature: string;
}

export type WalletError =
  | { readonly _tag: 'NoWallet' }
  | { readonly _tag: 'Refused' } // the person said no in their wallet (EIP-1193 code 4001)
  | { readonly _tag: 'Failed'; readonly message: string };

const noWallet: WalletError = { _tag: 'NoWallet' };

export const wallet = defineDriver<WalletInput, Signed, WalletError>({
  name: 'wallet',
  run: async (input) => {
    const ethereum = (window as unknown as { ethereum?: Ethereum }).ethereum;
    if (ethereum === undefined) {
      throw noWallet;
    }
    let address: string;
    let message: string;
    if (input._tag === 'SignIn') {
      const accounts = await ethereum.request({ method: 'eth_requestAccounts' });
      address = Array.isArray(accounts) && typeof accounts[0] === 'string' ? accounts[0] : '';
      if (!/^0x[0-9a-fA-F]{40}$/.test(address)) {
        throw { _tag: 'Failed', message: 'The wallet gave no account.' } satisfies WalletError;
      }
      message = signInMessage({
        host: location.host, origin: location.origin, address, chainId: input.chainId, nonce: input.nonce, issuedAt: new Date(),
      });
    } else {
      ({ address, message } = input);
    }
    const signature = await ethereum.request({ method: 'personal_sign', params: [toHex(message), address] });
    if (typeof signature !== 'string') {
      throw { _tag: 'Failed', message: 'The wallet answered with no signature.' } satisfies WalletError;
    }
    return { address, message, signature };
  },
  concurrency: 'exhaust',
  toError: (cause): WalletError => {
    const c = cause as { _tag?: unknown; code?: unknown; message?: unknown } | null;
    if (c?._tag === 'NoWallet' || c?._tag === 'Refused' || c?._tag === 'Failed') {
      return c as WalletError;
    }
    if (c?.code === 4001) {
      return { _tag: 'Refused' };
    }
    return { _tag: 'Failed', message: typeof c?.message === 'string' ? c.message : String(cause) };
  },
});

export const walletCommand = <M>(input: WalletInput, onSuccess: (s: Signed) => M, onFailure: (e: WalletError) => M): Command<M> =>
  command(wallet, input, { onSuccess, onFailure });

/** Why the wallet did not sign, for the member to read. */
export function walletReason(e: WalletError): string {
  switch (e._tag) {
    case 'NoWallet':
      return 'No Ethereum wallet was found in this browser. Install one, such as MetaMask, and reload this page.';
    case 'Refused':
      return 'Your wallet did not sign. Signing sends no transaction and costs nothing.';
    case 'Failed':
      return `Your wallet could not sign: ${e.message}`;
  }
}
