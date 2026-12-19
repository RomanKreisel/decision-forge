import { Injectable, inject } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { firstValueFrom } from 'rxjs';

/** Qualitative rerank label; the UI never shows a cosine percentage. */
export type SearchMatchRating = 'high' | 'medium' | 'low';

export interface AiSearchHit {
  id: string;
  reference: string;
  title: string;
  status: string;
  date: string;
  labels?: string[];
  rating?: SearchMatchRating;
}

export interface AiSearchResponse {
  answer?: string;
  hits: AiSearchHit[];
  eligibleCount: number;
  statusCounts: Record<string, number>;
  fallback?: boolean;
  fallbackKind?: string;
  fallbackReason?: string;
}

/**
 * Explicit semantic search: `GET /api/ai/search` embeds the query, reranks the
 * cosine candidates with the configured search model, and optionally answers a
 * question-shaped query. Callers gate it on AI + a stored key.
 */
@Injectable({ providedIn: 'root' })
export class AiSearchService {
  private readonly http = inject(HttpClient);

  async search(query: string, statuses: readonly string[]): Promise<AiSearchResponse> {
    const params: Record<string, string> = { q: query };
    if (statuses.length > 0) {
      params['status'] = statuses.join(',');
    }
    const body = await firstValueFrom(this.http.get<AiSearchResponse>('/api/ai/search', { params }));
    return {
      answer: body?.answer,
      hits: (body?.hits ?? []).map((hit) => ({
        ...hit,
        rating: hit.rating === 'high' || hit.rating === 'medium' || hit.rating === 'low' ? hit.rating : undefined,
      })),
      eligibleCount: body?.eligibleCount ?? 0,
      statusCounts: body?.statusCounts ?? {},
      fallback: body?.fallback === true,
      fallbackKind: typeof body?.fallbackKind === 'string' ? body.fallbackKind : '',
      fallbackReason: typeof body?.fallbackReason === 'string' ? body.fallbackReason : '',
    };
  }
}
