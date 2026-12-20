import { Injectable } from '@angular/core';
import { searchAiAdrs } from './api/generated';
import type { SearchAdrsBody, SearchHitBody } from './api/generated';
import { apiErrorDetail } from './api/transport';

/** Qualitative rerank label; the UI never shows a cosine percentage. */
export type SearchMatchRating = NonNullable<SearchHitBody['rating']>;

/** One ranked semantic hit from the generated contract. */
export type AiSearchHit = SearchHitBody;

/**
 * Explicit semantic search: `GET /api/ai/search` embeds the query, reranks the
 * cosine candidates with the configured search model, and optionally answers a
 * question-shaped query. Callers gate it on AI + a stored key.
 */
@Injectable({ providedIn: 'root' })
export class AiSearchService {
  async search(query: string, statuses: readonly string[]): Promise<SearchAdrsBody> {
    const result = await searchAiAdrs({
      query: {
        q: query,
        ...(statuses.length > 0 ? { status: [...statuses] } : {}),
      },
    });
    if (result.error || result.data === undefined) {
      const detail = apiErrorDetail(result.error, result.response?.status);
      throw new Error(detail === '' ? 'search request failed' : detail, {
        cause: { status: result.response?.status },
      });
    }
    return result.data;
  }
}
