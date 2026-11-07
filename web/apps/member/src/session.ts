// What a page says to the shell: the session has ended.
import { outputs, type Command } from '@gyral/core';
import type { PageOut } from './ctx.ts';

export const emitPage = outputs<PageOut>();

/** A 401 means the session has ended: tell the shell. */
export const unauthorized = (status: number): Command<never>[] => (status === 401 ? [emitPage({ _tag: 'Unauthorized' })] : []);
