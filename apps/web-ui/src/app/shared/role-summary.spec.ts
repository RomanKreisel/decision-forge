import { summarizeRoles } from './role-summary';
import type { RoleMember } from '../core/model/adr.model';

function member(name: string, email = 'person@example.com'): RoleMember {
  return { name, email };
}

describe('summarizeRoles', () => {
  it('shows 0 when there is no role member', () => {
    expect(summarizeRoles([])).toBe('0');
  });

  it('shows the first name of a single member', () => {
    expect(summarizeRoles([member('Roman Kreisel')])).toBe('Roman');
  });

  it('shows the first names of up to three members without an overflow', () => {
    expect(
      summarizeRoles([
        member('Ada Lovelace'),
        member('Grace Hopper'),
        member('Alan Turing'),
      ]),
    ).toBe('Ada, Grace, Alan');
  });

  it('adds an overflow count beyond three members', () => {
    expect(
      summarizeRoles([
        member('Ada Lovelace'),
        member('Grace Hopper'),
        member('Alan Turing'),
        member('Edsger Dijkstra'),
        member('Barbara Liskov'),
      ]),
    ).toBe('Ada, Grace, Alan +2');
  });

  it('falls back to the email when the name is blank', () => {
    expect(summarizeRoles([member('  ', 'ada@example.com')])).toBe('ada@example.com');
  });
});
