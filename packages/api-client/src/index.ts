import createClient from 'openapi-fetch';
import type { components, paths } from './schema';

export type { components, paths };
export type Schemas = components['schemas'];

// A failed call, with the problem details the API sent.
export class ApiError extends Error
{
  readonly status: number;
  readonly code: string;
  readonly fields: Record<string, string>;

  constructor(
    status: number,
    code: string,
    message: string,
    fields: Record<string, string> = {},
  )
  {
    super(message);
    this.status = status;
    this.code = code;
    this.fields = fields;
  }
}

type Result<Data> = {
  data?: Data;
  error?: unknown;
  response: Response;
};

// Returns the data of a call, or throws an ApiError built from the problem body.
export async function unwrap<Data>(call: Promise<Result<Data>>): Promise<Data>
{
  const result = await call;

  if (result.error !== undefined || !result.response.ok)
  {
    const problem = (result.error ?? {}) as { code?: string; title?: string; fields?: Record<string, string> };

    throw new ApiError(result.response.status, problem.code ?? 'error', problem.title ?? 'Something went wrong.', problem.fields);
  }

  return result.data as Data;
}

// One typed client per app. The CSRF token from /me or /admin/me is attached to every change request.
export function createApi(baseUrl = '/api/v1')
{
  let csrfToken = '';
  const client = createClient<paths>({ baseUrl, credentials: 'same-origin' });

  client.use({
    onRequest({ request })
    {
      if (csrfToken && request.method !== 'GET' && request.method !== 'HEAD')
      {
        request.headers.set('X-CSRF-Token', csrfToken);
      }

      return request;
    },
  });

  return {
    client,
    setCsrfToken(token: string): void
    {
      csrfToken = token;
    },
  };
}

export type Api = ReturnType<typeof createApi>;
