/** Minimal person shape needed for a compact role summary. */
export interface NamedRoleMember {
  name: string;
  email: string;
}

/** How many role-member first names a compact summary shows before `+n`. */
export const ROLE_SUMMARY_LIMIT = 3;

/**
 * Compact role summary shared by the read view header and the editor chip: the
 * first names of up to three people across all MADR roles, then `+n` for the
 * rest, or `0` when there are none. Falls back to the email when a name is
 * blank.
 */
export function summarizeRoles(members: readonly NamedRoleMember[]): string {
  if (members.length === 0) {
    return '0';
  }
  const firstNames = members.slice(0, ROLE_SUMMARY_LIMIT).map(member => {
    const name = member.name.trim();
    return name === '' ? member.email : (name.split(/\s+/)[0] ?? name);
  });
  const extra = members.length - firstNames.length;
  const summary = firstNames.join(', ');
  return extra > 0 ? `${summary} +${extra}` : summary;
}
