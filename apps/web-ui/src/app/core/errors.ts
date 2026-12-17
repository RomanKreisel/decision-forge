export class PreconditionFailedError extends Error {
  constructor(message = 'errors.adr.preconditionFailed') {
    super(message);
    this.name = 'PreconditionFailedError';
  }
}

export class AdrValidationRejectedError extends Error {
  constructor(message = 'errors.adr.validationRejected') {
    super(message);
    this.name = 'AdrValidationRejectedError';
  }
}

/**
 * The draft does not satisfy the API request schema (for example a role member
 * without a name or email). The server rejects it with 422 before lint findings
 * can be computed, so the carried detail names the offending field instead.
 */
export class AdrSchemaRejectedError extends Error {
  constructor(readonly detail: string) {
    super(detail === '' ? 'errors.adr.schemaRejected' : detail);
    this.name = 'AdrSchemaRejectedError';
  }
}

export class ConfigValidationError extends Error {
  constructor(message = 'errors.config.validationRejected') {
    super(message);
    this.name = 'ConfigValidationError';
  }
}
