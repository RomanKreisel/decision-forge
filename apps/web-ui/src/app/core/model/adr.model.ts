import type {
  AdrBody,
  AdrListItem as ApiAdrListItem,
  AdrTemplateBody,
  FindingBody,
  LabelSuggestionBody,
  LabelSuggestionResultBody,
  RoleMemberBody,
} from '../api/generated';

export type AdrStatus = AdrBody['status'];
export type AdrTemplate = AdrTemplateBody;
export type RoleMember = RoleMemberBody;
export type AdrListItem = ApiAdrListItem;
export type AdrDetail = AdrBody;
export type AdrCreatePayload = AdrBody;
export type AdrUpdatePayload = AdrBody;
export type Finding = FindingBody;
export type FindingSeverity = FindingBody['severity'];
export type { LabelSuggestionBody, LabelSuggestionResultBody };

/** MADR 4.0 roles, keyed by the frontmatter field they are stored in. */
export type AdrRole = 'decision-makers' | 'consulted' | 'informed';

export const ADR_ROLES: readonly AdrRole[] = ['decision-makers', 'consulted', 'informed'];

/** A role member plus the role it belongs to, as used by the editor. */
export interface AdrRoleMember {
  role: AdrRole;
  name: string;
  email: string;
  stance: string;
}
