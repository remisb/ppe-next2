/**
 * A non-2xx API response. `message` is the API's `{"error": ...}` text when
 * present; `reference`, on a 500, is the request's ID, which finds the error
 * on Administration's System screen and in the API's log.
 */
export class ApiError extends Error {
  readonly status: number
  readonly reference: string | undefined
  /** On a 409, the record the conflict is with: the asset that already has the SIM or inventory number. */
  readonly existingId: string | undefined
  /** On a refused batch (Scan SIMs), the refused row, counted from 0. */
  readonly index: number | undefined
  /** On a 409 for an identity document, which duplicate: document_on_file or other_employee. */
  readonly conflict: string | undefined
  /** On a 400 for an identity document, its MRZ's problems, as codes and fields. */
  readonly problems: { code: string; field?: string }[] | undefined
  /** On a 400 for a person's qualifications, what the topology's rules found (ADR 0011). */
  readonly findings: { code: string; path?: string; tag?: string; record?: string }[] | undefined
  /** On a refused Publish of the qualifications topology's draft, what Check draft found (slice Q5a). */
  readonly topologyProblems: { code: string; item?: string }[] | undefined
  /**
   * The error's stable name, the body's `code` (such as `supplier.code_taken` or
   * `order.price_missing`), to tell refusals apart without reading the message.
   * A 401, a 500 and plain-text answers have none.
   */
  readonly code: string | undefined

  constructor(
    status: number,
    message: string,
    reference?: string,
    existingId?: string,
    index?: number,
    details: {
      conflict?: string
      problems?: { code: string; field?: string }[]
      findings?: { code: string; path?: string; tag?: string; record?: string }[]
      topologyProblems?: { code: string; item?: string }[]
      code?: string
    } = {},
  ) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.reference = reference
    this.existingId = existingId
    this.index = index
    this.conflict = details.conflict
    this.problems = details.problems
    this.findings = details.findings
    this.topologyProblems = details.topologyProblems
    this.code = details.code
  }

  /** The reference as people quote it: its first 8 characters, enough to grep the log. */
  get shortReference(): string | undefined {
    return this.reference?.slice(0, 8)
  }

  get isUnauthenticated(): boolean {
    return this.status === 401
  }
  get isForbidden(): boolean {
    return this.status === 403
  }
  get isNotFound(): boolean {
    return this.status === 404
  }
  get isConflict(): boolean {
    return this.status === 409
  }
  /** 400, or a problem's 422 (the foundation's modules answer invalid input so). */
  get isValidation(): boolean {
    return this.status === 400 || this.status === 422
  }
}

/**
 * The network did not answer (offline, server down). Distinct from ApiError so
 * a screen can offer Retry without implying the request was rejected.
 */
export class NetworkError extends Error {
  constructor(cause: unknown) {
    super('The server could not be reached. Check your connection and retry.', { cause })
    this.name = 'NetworkError'
  }
}
