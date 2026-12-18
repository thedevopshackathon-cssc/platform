import { describe, expect, it } from 'vitest';
import { ApiError, unwrap } from './index.ts';

// A stand-in for what openapi-fetch returns.
const reply = (
  status: number,
  data?: unknown,
  error?: unknown,
) => Promise.resolve({ data, error, response: new Response(null, { status }) });

describe('unwrap', () =>
{
  it('returns the data of a good call', async () =>
  {
    await expect(unwrap(reply(200, { ok: true }))).resolves.toEqual({ ok: true });
  });

  it('turns a problem body into an ApiError with its code and fields', async () =>
  {
    const problem = { code: 'invalid_input', title: 'Some fields need fixing.', fields: { email: 'Enter a valid email address.' } };

    await expect(unwrap(reply(422, undefined, problem))).rejects.toMatchObject({
      status: 422,
      code: 'invalid_input',
      message: 'Some fields need fixing.',
      fields: { email: 'Enter a valid email address.' },
    });
  });

  it('still fails with a plain message when the body is not a problem', async () =>
  {
    const failure = await unwrap(reply(502, undefined, undefined)).catch((error: unknown) => error);

    expect(failure).toBeInstanceOf(ApiError);
    expect((failure as ApiError).status).toBe(502);
  });
});
