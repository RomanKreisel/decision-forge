import { describe, expect, it } from 'vitest';
import { parseApiErrorBody } from './transport';

describe('parseApiErrorBody', () => {
  it('reads top-level RFC 9457 problem fields', () => {
    const parsed = parseApiErrorBody({
      type: 'urn:decision-forge:problem:run_active',
      title: 'Conflict',
      status: 409,
      detail: 'a chat run is already active',
      code: 'run_active',
    }, 409);
    expect(parsed).toMatchObject({
      status: 409,
      code: 'run_active',
      detail: 'a chat run is already active',
    });
  });

  it('falls back to the problem type when no explicit code is present', () => {
    const parsed = parseApiErrorBody({
      type: 'urn:decision-forge:problem:attachment/not_found',
      detail: 'attachment not found',
    });
    expect(parsed.code).toBe('attachment/not_found');
  });

  it('keeps legacy nested error bodies readable', () => {
    const parsed = parseApiErrorBody({ error: { code: 'legacy_code', message: 'legacy detail' } });
    expect(parsed.code).toBe('legacy_code');
    expect(parsed.message).toBe('legacy detail');
  });

  it('ignores about:blank as a code', () => {
    expect(parseApiErrorBody({ type: 'about:blank' }).code).toBeUndefined();
  });
});
