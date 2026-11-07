// What every page of the console shares: the session it acts in, given by
// the shell, and the one thing it tells the shell.
import { outputs, prop } from '@gyral/core';
import { z } from 'zod';
import type { Session } from './api.ts';

/** The session a page acts in, as the shell hands it down (a property, never an attribute). */
export const SessionProp = z.object({ api: z.string(), token: z.string() });

export interface PageProps {
  readonly session: Session;
}

export const pageProps = { session: prop.value(SessionProp, { required: true }) };

/** Fleet control no longer knows the token: the shell signs the operator out. */
export type PageOut = { readonly _tag: 'Unauthorized' };

export const emitPage = outputs<PageOut>();
