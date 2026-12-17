/**
 * Minimal SSE parser for the chat stream (SSE over POST per the SSE ADR).
 *
 * The parser consumes raw text chunks and buffers them across chunk
 * boundaries: a frame can arrive split mid-name, mid-JSON, or with its blank
 * terminator in the next chunk. It emits one entry per complete event frame;
 * comment lines (heartbeats) and field lines other than `event:`/`data:` are
 * ignored. Multi-line data fields are joined with `\n` per the SSE spec.
 */
export interface SseFrame {
  event: string;
  data: string;
}

export class SseParser {
  private buffer = '';
  private currentEvent = '';
  private dataLines: string[] = [];

  /** Feeds one raw chunk and returns all complete frames it completed. */
  push(chunk: string): SseFrame[] {
    this.buffer += chunk;
    const frames: SseFrame[] = [];
    // SSE frames are separated by a blank line. The regex keeps the
    // separators out of the frames and tolerates \r\n.
    const terminator = /\r?\n\r?\n/g;
    let match: RegExpExecArray | null;
    let cursor = 0;
    while ((match = terminator.exec(this.buffer)) !== null) {
      const frame = this.dispatch(this.buffer.slice(cursor, match.index));
      if (frame !== null) {
        frames.push(frame);
      }
      cursor = match.index + match[0].length;
    }
    this.buffer = this.buffer.slice(cursor);
    return frames;
  }

  /** Flushes a trailing frame that ended without a final blank line. */
  end(): SseFrame[] {
    const remaining = this.buffer;
    this.buffer = '';
    if (remaining.trim() === '') {
      return [];
    }
    const frame = this.dispatch(remaining);
    return frame === null ? [] : [frame];
  }

  /** Returns null for blocks with neither an event nor data (comments). */
  private dispatch(block: string): SseFrame | null {
    for (const rawLine of block.split(/\r?\n/)) {
      const line = rawLine.endsWith('\r') ? rawLine.slice(0, -1) : rawLine;
      if (line.startsWith(':')) {
        continue; // heartbeat or comment
      }
      if (line.startsWith('event:')) {
        this.currentEvent = line.slice('event:'.length).trim();
      } else if (line.startsWith('data:')) {
        this.dataLines.push(line.slice('data:'.length).replace(/^ /, ''));
      }
      // Other field names (id:, retry:, unknown) are ignored by design.
    }
    const data = this.dataLines.join('\n');
    if (this.currentEvent === '' && data === '') {
      this.currentEvent = '';
      this.dataLines = [];
      return null;
    }
    const frame: SseFrame = { event: this.currentEvent, data };
    this.currentEvent = '';
    this.dataLines = [];
    return frame;
  }
}

/**
 * Decodes one chat event payload. Returns null for frames without data
 * (comments) or with unparseable JSON; callers skip those.
 */
export function decodeChatFrame<T>(frame: SseFrame): T | null {
  if (!frame.data) {
    return null;
  }
  try {
    return JSON.parse(frame.data) as T;
  } catch {
    return null;
  }
}
