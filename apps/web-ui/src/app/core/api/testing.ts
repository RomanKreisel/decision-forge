import { afterEach, beforeEach } from 'vitest';
import { client } from './generated/client.gen';

export function useHttpClientBaseUrl(baseUrl = 'http://localhost'): void {
  beforeEach(() => {
    client.setConfig({ baseUrl });
  });
  afterEach(() => {
    client.setConfig({ baseUrl: '' });
  });
}
