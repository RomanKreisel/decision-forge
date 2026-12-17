import { describe, expect, it } from 'vitest';
import { toKebab } from './to-kebab.util';

describe('toKebab', () => {
  it.each([
    ['Go for Backend and CLI', 'go-for-backend-and-cli'],
    ['API Versioning: Date-based per Endpoint', 'api-versioning-date-based-per-endpoint'],
    ['Angular with Signals for Frontend', 'angular-with-signals-for-frontend'],
    ['CLI Scope and Local Server Pattern', 'cli-scope-and-local-server-pattern'],
    ['  Leading and trailing spaces  ', 'leading-and-trailing-spaces'],
    ['Multiple   Spaces', 'multiple-spaces'],
    ['UPPER CASE', 'upper-case'],
    ['MixedCaseString', 'mixedcasestring'],
    ['Numbers 123 and Symbols !@#', 'numbers-123-and-symbols'],
    ['---Leading dashes---', 'leading-dashes'],
    ['Trailing-dashes---', 'trailing-dashes'],
    ['', ''],
    ['!!!', ''],
    ['a', 'a'],
    ['A B C', 'a-b-c'],
  ])('toKebab(%j) === %j', (title, expected) => {
    expect(toKebab(title)).toBe(expected);
  });

  it.each([
    ['Go for Backend and CLI', 'go-for-backend-and-cli'],
    ['CLI Scope and Local Server Pattern', 'cli-scope-and-local-server-pattern'],
    ['ADR Structure Definition', 'adr-structure-definition'],
    ['API Versioning: Date-based per Endpoint', 'api-versioning-date-based-per-endpoint'],
    ['Organization-based Isolation for ADR Workspaces', 'organization-based-isolation-for-adr-workspaces'],
  ])('matches the canonical filename portion for %j', (title, expected) => {
    expect(toKebab(title)).toBe(expected);
  });
});
