import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { AttachmentResolverService } from './attachment-resolver.service';
import { AttachmentService } from './attachment.service';

const UUID = '1234abcd-1111-4111-8111-111111111111';
const PATH = `attachments/${UUID}/diagram.png`;

describe('AttachmentResolverService scopes', () => {
  let resolver: AttachmentResolverService;
  let fetchBytes: ReturnType<typeof vi.fn>;
  let createObjectURL: ReturnType<typeof vi.fn>;
  let revokeObjectURL: ReturnType<typeof vi.fn>;
  const originalCreate = Object.getOwnPropertyDescriptor(URL, 'createObjectURL');
  const originalRevoke = Object.getOwnPropertyDescriptor(URL, 'revokeObjectURL');

  beforeEach(() => {
    let nextUrl = 0;
    createObjectURL = vi.fn(() => `blob:test-${++nextUrl}`);
    revokeObjectURL = vi.fn();
    Object.defineProperty(URL, 'createObjectURL', {
      value: createObjectURL,
      configurable: true,
      writable: true,
    });
    Object.defineProperty(URL, 'revokeObjectURL', {
      value: revokeObjectURL,
      configurable: true,
      writable: true,
    });
    fetchBytes = vi.fn(async () => new Blob(['image']));
    TestBed.configureTestingModule({
      providers: [
        { provide: AttachmentService, useValue: { fetchBytes } as unknown as AttachmentService },
      ],
    });
    resolver = TestBed.inject(AttachmentResolverService);
  });

  afterEach(() => {
    if (originalCreate === undefined) {
      Reflect.deleteProperty(URL, 'createObjectURL');
    } else {
      Object.defineProperty(URL, 'createObjectURL', originalCreate);
    }
    if (originalRevoke === undefined) {
      Reflect.deleteProperty(URL, 'revokeObjectURL');
    } else {
      Object.defineProperty(URL, 'revokeObjectURL', originalRevoke);
    }
    TestBed.resetTestingModule();
  });

  it('keeps a shared blob URL alive until the last live scope releases it', async () => {
    const first = resolver.createScope();
    const second = resolver.createScope();

    const [firstUrl, secondUrl] = await Promise.all([first.ensure(PATH), second.ensure(PATH)]);

    expect(firstUrl).toBe('blob:test-1');
    expect(secondUrl).toBe('blob:test-1');
    expect(fetchBytes).toHaveBeenCalledTimes(1);

    first.release();
    expect(revokeObjectURL).not.toHaveBeenCalled();
    expect(resolver.resolve(PATH)).toBe('blob:test-1');

    second.release();
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:test-1');
    expect(resolver.resolve(PATH)).toBe(PATH);
  });

  it('revokes a blob URL whose only scope released while the fetch was pending', async () => {
    let resolveFetch: (blob: Blob) => void = () => undefined;
    fetchBytes.mockReturnValueOnce(new Promise<Blob>((resolve) => {
      resolveFetch = resolve;
    }));
    const scope = resolver.createScope();

    const loading = scope.ensure(PATH);
    scope.release();
    resolveFetch(new Blob(['late']));
    await loading;

    expect(revokeObjectURL).toHaveBeenCalledWith('blob:test-1');
    expect(resolver.resolve(PATH)).toBe(PATH);
  });

  it('recreates a blob URL after every previous scope was released', async () => {
    const first = resolver.createScope();
    await first.ensure(PATH);
    first.release();

    const second = resolver.createScope();
    const url = await second.ensure(PATH);

    expect(url).toBe('blob:test-2');
    expect(fetchBytes).toHaveBeenCalledTimes(2);
    second.release();
  });
});
