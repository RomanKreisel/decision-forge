import { describe, expect, it } from 'vitest';
import { groupTurnParts } from './chat-timeline';
import type { ChatTurnPartBody } from '../../core/api/generated';

function text(value: string): ChatTurnPartBody {
  return { kind: 'text', text: value };
}

function tool(name: string): ChatTurnPartBody {
  return { kind: 'tool', tool: { name, ok: true, summary: name } };
}

describe('groupTurnParts', () => {
  it('groups consecutive tool parts and keeps text between groups', () => {
    const blocks = groupTurnParts([
      text('before'),
      tool('decision-forge.read_adr'),
      tool('decision-forge.search_adrs_keyword'),
      text('after'),
      tool('decision-forge.update_adr'),
    ]);

    expect(blocks.map((block) => block.kind)).toEqual(['text', 'tools', 'text', 'tools']);
    expect(blocks[1]?.entries?.map((entry) => entry.index)).toEqual([1, 2]);
    expect(blocks[1]?.entries?.[1]?.part.tool?.name).toBe('decision-forge.search_adrs_keyword');
    expect(blocks[3]?.entries?.map((entry) => entry.index)).toEqual([4]);
  });

  it('skips empty text and tool parts without a tool record', () => {
    const blocks = groupTurnParts([
      text(''),
      { kind: 'tool' },
      tool('decision-forge.read_adr'),
    ]);

    expect(blocks).toHaveLength(1);
    expect(blocks[0]?.kind).toBe('tools');
    expect(blocks[0]?.entries).toHaveLength(1);
  });
});
