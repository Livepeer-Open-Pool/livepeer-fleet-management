// What every page of the member site acts with: the regions, the session's
// token, and the wallet the member signed in with.
import { prop } from '@gyral/core';
import { Region } from '@lfm/regions';
import { z } from 'zod';

export const MemberCtx = z.object({ regions: z.array(Region).readonly(), token: z.string(), address: z.string() });
export type MemberCtx = z.infer<typeof MemberCtx>;

export const pageProps = { ctx: prop.value(MemberCtx, { required: true }) };
export interface PageProps {
  readonly ctx: MemberCtx;
}

/** A region no longer accepts the session: the shell signs the member out. */
export type PageOut = { readonly _tag: 'Unauthorized' };
