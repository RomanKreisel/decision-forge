import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { AttachmentError, AttachmentService } from './attachment.service';
import { ApiTransportService } from './api-transport.service';
import { useHttpClientBaseUrl } from './api/testing';
import type { AttachmentBody } from './api/generated';

const attachment: AttachmentBody = {
  filename: 'diagram.png',
  path: 'attachments/adr-1/diagram.png',
  size: 42,
  contentType: 'image/png',
  hash: 'abc123',
  inline: true,
  ref: 'adr://adr-1/attachment/diagram.png',
};

function mockFetchResponse(
  body: unknown,
  { ok = true, status = 200 }: { ok?: boolean; status?: number } = {},
): Response {
  const text = JSON.stringify(body);
  return {
    ok,
    status,
    headers: new Headers({ 'content-type': 'application/json' }),
    text: async () => text,
    json: async () => body,
    blob: async () => new Blob([text]),
  } as unknown as Response;
}

function lastRequest(): Request {
  return vi.mocked(globalThis.fetch).mock.calls.at(-1)?.[0] as unknown as Request;
}

describe('AttachmentService', () => {
  let service: AttachmentService;

  useHttpClientBaseUrl();

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        { provide: ApiTransportService, useValue: { fetch: vi.fn() } as unknown as ApiTransportService },
      ],
    });
    service = TestBed.inject(AttachmentService);
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(mockFetchResponse(attachment));
  });

  afterEach(() => {
    vi.restoreAllMocks();
    TestBed.resetTestingModule();
  });

  it('uploads a file as multipart form data to the ADR collection', async () => {
    const transport = TestBed.inject(ApiTransportService);
    vi.mocked(transport.fetch).mockResolvedValue(mockFetchResponse(attachment));
    const file = new File(['png bytes'], 'diagram.png', { type: 'image/png' });

    await expect(service.upload('adr 1', file)).resolves.toEqual(attachment);

    const [url, init] = vi.mocked(transport.fetch).mock.calls[0] as [string, RequestInit];
    expect(url).toBe('/api/adrs/adr%201/attachments');
    expect(init.method).toBe('POST');
    expect(init.body).toBeInstanceOf(FormData);
    const sent = (init.body as FormData).get('file');
    expect(sent).toBeInstanceOf(File);
    expect((sent as File).name).toBe('diagram.png');
  });

  it('maps an upload failure to AttachmentError with the server detail and status', async () => {
    const transport = TestBed.inject(ApiTransportService);
    vi.mocked(transport.fetch).mockResolvedValue(
      mockFetchResponse({ detail: 'file too large' }, { ok: false, status: 413 }),
    );

    const error = await service
      .upload('adr-1', new File(['x'], 'big.bin'))
      .catch((err: unknown) => err);

    expect(error).toBeInstanceOf(AttachmentError);
    expect(error).toMatchObject({ message: 'file too large', status: 413 });
  });

  it('lists the attachments of an ADR', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(mockFetchResponse([attachment]));
    await expect(service.list('adr-1')).resolves.toEqual([attachment]);

    expect(new URL(lastRequest().url).pathname).toBe('/api/adrs/adr-1/attachments');
    expect(lastRequest().method).toBe('GET');
  });

  it('falls back to an action message when a list request fails without detail', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(mockFetchResponse({}, { ok: false, status: 500 }));

    await expect(service.list('adr-1')).rejects.toMatchObject({
      message: 'attachment list failed: 500',
      status: 500,
    });
  });

  it('fetches the bytes of one attachment', async () => {
    const transport = TestBed.inject(ApiTransportService);
    vi.mocked(transport.fetch).mockResolvedValue(mockFetchResponse(attachment));

    const blob = await service.fetchBytes('adr-1', 'my file.png');

    expect(blob).toBeInstanceOf(Blob);
    expect(vi.mocked(transport.fetch)).toHaveBeenCalledWith(
      '/api/adrs/adr-1/attachments/my%20file.png',
    );
  });

  it('surfaces a fetch failure with the HTTP status', async () => {
    const transport = TestBed.inject(ApiTransportService);
    vi.mocked(transport.fetch).mockResolvedValue(
      mockFetchResponse({ detail: 'missing' }, { ok: false, status: 404 }),
    );

    await expect(service.fetchBytes('adr-1', 'gone.png')).rejects.toMatchObject({
      message: 'missing',
      status: 404,
    });
  });

  it('replaces an attachment with the quoted hash precondition', async () => {
    const transport = TestBed.inject(ApiTransportService);
    vi.mocked(transport.fetch).mockResolvedValue(mockFetchResponse(attachment));
    const file = new File(['new'], 'diagram.png', { type: 'image/png' });

    await expect(service.replace('adr-1', 'diagram.png', file, 'abc123')).resolves.toEqual(
      attachment,
    );

    const [url, init] = vi.mocked(transport.fetch).mock.calls[0] as [string, RequestInit];
    expect(url).toBe('/api/adrs/adr-1/attachments/diagram.png');
    expect(init.method).toBe('PUT');
    expect(init.headers).toEqual({ 'If-Match': '"abc123"' });
    expect(init.body).toBeInstanceOf(FormData);
  });

  it('omits If-Match when replacing without a known hash', async () => {
    const transport = TestBed.inject(ApiTransportService);
    vi.mocked(transport.fetch).mockResolvedValue(mockFetchResponse(attachment));
    const file = new File(['new'], 'diagram.png', { type: 'image/png' });

    await service.replace('adr-1', 'diagram.png', file);

    const [, init] = vi.mocked(transport.fetch).mock.calls[0] as [string, RequestInit];
    expect(init.headers).toEqual({});
  });

  it('renames an attachment and encodes the path segments', async () => {
    await expect(service.rename('adr-1', 'old name.png', 'new name.png')).resolves.toEqual(
      attachment,
    );

    const request = lastRequest();
    expect(request.method).toBe('PATCH');
    expect(new URL(request.url).pathname).toBe('/api/adrs/adr-1/attachments/old%20name.png');
    expect(JSON.parse(await request.text())).toEqual({ name: 'new name.png' });
  });

  it('reports a failed rename as AttachmentError', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(
      mockFetchResponse({ detail: 'name already exists' }, { ok: false, status: 409 }),
    );

    await expect(service.rename('adr-1', 'a.png', 'b.png')).rejects.toMatchObject({
      message: 'name already exists',
      status: 409,
    });
  });

  it('deletes an attachment', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(mockFetchResponse(attachment));

    await service.delete('adr-1', 'diagram.png');

    expect(lastRequest().method).toBe('DELETE');
    expect(new URL(lastRequest().url).pathname).toBe('/api/adrs/adr-1/attachments/diagram.png');
  });

  it('reports a failed delete', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(mockFetchResponse({}, { ok: false, status: 404 }));

    await expect(service.delete('adr-1', 'gone.png')).rejects.toMatchObject({
      message: 'attachment delete failed: 404',
      status: 404,
    });
  });
});
