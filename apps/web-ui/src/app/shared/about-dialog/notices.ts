/** One component entry from the generated NOTICES.txt document. */
export interface NoticeComponent {
  name: string;
  license: string;
  source: string;
  text: string;
}

/** One `##` group of components from the generated NOTICES.txt document. */
export interface NoticeGroup {
  name: string;
  components: NoticeComponent[];
}

const GROUP_HEADING = /^## (.+)$/;
const COMPONENT_HEADING = /^### (.+)$/;
const LICENSE_PREFIX = 'License: ';
const SOURCE_PREFIX = 'Source: ';
const COMPONENT_HEADER_LINES = 2;

function startsComponent(lines: string[], index: number): boolean {
  return COMPONENT_HEADING.test(lines[index] ?? '') && (lines[index + 1] ?? '').startsWith(LICENSE_PREFIX);
}

/**
 * Splits the generated notices text into its `##` groups and `###` components.
 * A component heading only counts when the next line is its `License:` line, so
 * headings embedded in a license text cannot split a component.
 */
export function parseNotices(raw: string): NoticeGroup[] {
  const lines = raw.replace(/\r\n/g, '\n').split('\n');
  const groups: NoticeGroup[] = [];
  let group: NoticeGroup | undefined;
  let index = 0;
  while (index < lines.length) {
    const line = lines[index] ?? '';
    const groupMatch = GROUP_HEADING.exec(line);
    if (groupMatch !== null) {
      group = { name: (groupMatch[1] ?? '').trim(), components: [] };
      groups.push(group);
      index++;
      continue;
    }
    if (group && startsComponent(lines, index)) {
      const componentMatch = COMPONENT_HEADING.exec(line);
      const name = (componentMatch?.[1] ?? '').trim();
      const license = (lines[index + 1] ?? '').slice(LICENSE_PREFIX.length).trim();
      index += COMPONENT_HEADER_LINES;
      let source = '';
      const sourceLine = lines[index] ?? '';
      if (sourceLine.startsWith(SOURCE_PREFIX)) {
        source = sourceLine.slice(SOURCE_PREFIX.length).trim();
        index++;
      }
      if (lines[index] === '') {
        index++;
      }
      const text: string[] = [];
      while (index < lines.length && !GROUP_HEADING.test(lines[index] ?? '') && !startsComponent(lines, index)) {
        text.push(lines[index] ?? '');
        index++;
      }
      group.components.push({ name, license, source, text: text.join('\n').trim() });
      continue;
    }
    index++;
  }
  return groups.filter((entry) => entry.components.length > 0);
}
