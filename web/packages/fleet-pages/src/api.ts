// The Control API, as the console calls it: every request carries the
// operator's token, every answer is decoded with its contract, and every
// refusal says why in fleet control's own words.
import type { Command } from '@gyral/core';
import { request, type HttpError } from '@gyral/http';
import { Error as ApiError } from '@lfm/contracts';
import type { RequestHandlers } from '@gyral/http';

/** Where fleet control is, and the token it knows the operator by. */
export interface Session {
  readonly api: string;
  readonly token: string;
}

type Method = 'GET' | 'POST' | 'PUT' | 'DELETE';

interface Call<O, M> {
  readonly body?: unknown;
  readonly schema?: RequestHandlers<O, M, M>['schema'];
  readonly onSuccess: (body: O) => M;
  readonly onFailure: (reason: string, status: number) => M;
  /** A lane of its own, so one row's request never cancels another's. */
  readonly key?: string;
}

/** A Control API request as a command. */
export function call<O, M>(session: Session, method: Method, path: string, c: Call<O, M>): Command<M> {
  return request<O, M, M>(
    {
      url: session.api.replace(/\/+$/, '') + path,
      method,
      headers: { Authorization: `Bearer ${session.token}` },
      ...(c.body === undefined ? {} : { body: c.body }),
    },
    {
      ...(c.schema === undefined ? {} : { schema: c.schema }),
      errorSchema: ApiError,
      onSuccess: c.onSuccess,
      onFailure: (error) => c.onFailure(reason(error), error._tag === 'HttpStatusError' ? error.status : 0),
      ...(c.key === undefined ? {} : { key: c.key }),
    },
  );
}

/** Why a request failed, for the operator to read. */
export function reason(error: HttpError): string {
  switch (error._tag) {
    case 'HttpStatusError': {
      if (error.status === 401) {
        return 'Fleet control does not know this token.';
      }
      const parsed = ApiError.safeParse(error.detail);
      return parsed.success ? parsed.data.error : `Fleet control answered ${String(error.status)}.`;
    }
    case 'HttpNetworkError':
      return 'Fleet control could not be reached.';
    case 'HttpTimeoutError':
      return 'Fleet control took too long to answer.';
    case 'HttpDecodeError':
      return 'Fleet control sent an answer the console could not read.';
  }
}
