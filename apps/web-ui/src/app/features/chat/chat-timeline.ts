import type { ChatTurnPartBody } from '../../core/api/generated';

/** One tool part with the index it had in the full turn timeline. */
export interface ChatToolEntry {
  part: ChatTurnPartBody;
  index: number;
}

/** One rendered block of an assistant turn: text or a run of consecutive tools. */
export interface ChatTimelineBlock {
  kind: 'text' | 'tools';
  key: string;
  text?: string;
  entries?: ChatToolEntry[];
}

/**
 * Groups consecutive tool parts so the conversation can collapse a long run of
 * tool calls into one expandable block. Text always breaks a group, preserving
 * the chronological relationship between prose and tools.
 */
export function groupTurnParts(parts: readonly ChatTurnPartBody[]): ChatTimelineBlock[] {
  const blocks: ChatTimelineBlock[] = [];
  for (let index = 0; index < parts.length; index += 1) {
    const part = parts[index];
    if (part === undefined) {
      continue;
    }
    if (part.kind === 'text') {
      if (part.text) {
        blocks.push({ kind: 'text', key: `text-${index}`, text: part.text });
      }
      continue;
    }
    if (part.tool === undefined || part.tool === null) {
      continue;
    }
    const last = blocks[blocks.length - 1];
    if (last?.kind === 'tools' && last.entries !== undefined) {
      last.entries.push({ part, index });
      continue;
    }
    blocks.push({ kind: 'tools', key: `tools-${index}`, entries: [{ part, index }] });
  }
  return blocks;
}
