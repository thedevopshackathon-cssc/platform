import { fileURLToPath } from 'node:url';
import SwaggerParser from '@apidevtools/swagger-parser';
import { describe, expect, it } from 'vitest';

// The API contract that the front-end clients are generated from.
const openApiPath = fileURLToPath(new URL('../../../api/openapi.yaml', import.meta.url));

describe('api/openapi.yaml', () =>
{
  it('is a valid OpenAPI 3.1 document with every reference resolvable', async () =>
  {
    const document = await SwaggerParser.validate(openApiPath);

    expect((document as { openapi?: string }).openapi).toBe('3.1.0');
  });

  it('has a unique operationId on every operation', async () =>
  {
    const document = await SwaggerParser.dereference(openApiPath);
    const operationIds: string[] = [];

    // Collect the operationId of every operation under every path.
    Object.values(document.paths ?? {}).forEach((pathItem) =>
    {
      Object.values(pathItem ?? {}).forEach((operation) =>
      {
        if (operation && typeof operation === 'object' && 'operationId' in operation)
        {
          operationIds.push(String(operation.operationId));
        }
      });
    });

    expect(operationIds.length).toBeGreaterThan(20);
    expect(new Set(operationIds).size).toBe(operationIds.length);
  });

  it('has no release endpoint driven by a timer or schedule', async () =>
  {
    const document = await SwaggerParser.dereference(openApiPath);
    const pathNames = Object.keys(document.paths ?? {});

    // Amendment 2: releases are admin actions only.
    expect(pathNames.filter((name) => /schedule|timer|cron/i.test(name))).toEqual([]);
  });
});
