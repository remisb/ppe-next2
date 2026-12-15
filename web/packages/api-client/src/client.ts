import { ApiError, NetworkError } from './errors.ts'
import type { PhotoUse } from './photo-uses.ts'
import type {
  AICall,
  AICallsQuery,
  AISettings,
  AISettingsInput,
  AIUsageReport,
  AccessReview,
  DocumentCheck,
  DocumentCheckInput,
  DocumentMatch,
  DocumentMatchInput,
  DocumentCopies,
  DocumentCopySide,
  PersonnelRetention,
  ShownDocument,
  DocumentValidity,
  IdentityDocument,
  IdentityDocumentInput,
  KeptScan,
  ScanMetaInput,
  MrzIssue,
  Asset,
  AssetDetail,
  AssetInput,
  AssetKind,
  AssetPage,
  AssetQuery,
  SimCardsReportQuery,
  AssetAssignment,
  AssetSummary,
  AssignmentFormInput,
  AssignmentFormResult,
  ConnectionStatus,
  CreateAssetInput,
  AddedSim,
  SimBatchInput,
  SimCodes,
  SimProblem,
  GiveAssetInput,
  HeldAsset,
  InventoryPrefix,
  Whereabouts,
  AuditEntry,
  AuditIntegrity,
  AuditPage,
  AuditQuery,
  AuditRecordKind,
  AuditVerification,
  BackupStatus,
  CatalogueIcon,
  CatalogueItem,
  CatalogueItemInput,
  CataloguePicture,
  Supplier,
  SupplierInput,
  Company,
  CompanyInput,
  EmployeeStatus,
  EmployInput,
  EmploymentInput,
  MigrisInput,
  NewEmployeeInput,
  CataloguePictureInput,
  ClientErrorReport,
  ConfirmationLink,
  Dashboard,
  Employee,
  EmployeePhoto,
  EmployeeDashboard,
  EmployeeInput,
  EmployeeSizesInput,
  EmployeeMatch,
  EmployeePair,
  EmployeeMergePreview,
  ErrorEvent,
  ErrorPage,
  ErrorQuery,
  HistoryQuery,
  ItemSet,
  ItemSetInput,
  Language,
  LiveSession,
  ConfirmResponse,
  Enrollment,
  LoginResponse,
  NextResponse,
  ManagerDashboard,
  MarkAsOrderedInput,
  Order,
  OrderPage,
  OrderRecord,
  Overview,
  PermissionInfo,
  PriceEntry,
  Resolution,
  ResolveInput,
  Role,
  RoleInput,
  SecurityPage,
  SecurityQuery,
  MailMessage,
  MailTemplate,
  LauncherApp,
  LauncherAppView,
  LauncherMine,
  AppChannel,
  AppReleases,
  ChannelInput,
  AppFeedback,
  AppFeedbackInput,
  AppInput,
  NewAppInput,
  MailTemplateKey,
  MailText,
  Settings,
  SimEmailKind,
  SignedCopy,
  VaultDetails,
  AskedField,
  DocumentTemplate,
  QualificationHoldings,
  QualificationsView,
  TopologyDraft,
  TopologyFinding,
  TopologyGroup,
  TopologyHolding,
  TopologyLock,
  TopologyProblem,
  TopologyTag,
  TopologySummary,
  TopologyVersion,
  GenerateInput,
  GeneratableTemplate,
  PdfAnswer,
  TemplateBody,
  DocxTemplateBody,
  RenderAnswer,
  TemplateFields,
  TemplateLanguage,
  VaultDocument,
  VaultHit,
  VaultPage,
  VaultQuery,
  VaultSubjectKind,
  VaultType,
  VaultVerification,
  SessionResponse,
  SignedInDevice,
  SimProvidersInput,
  Sizes,
  SupplierChatInput,
  SystemStatus,
  WorkerStatus,
  UsageReport,
  User,
  UserCreateInput,
  UserUpdateInput,
  Share,
  ShareCreated,
  SharedView,
  ShareInput,
} from './types.ts'

/**
 * The app sending requests, by its slug (X-PPE-App): workwear, admin,
 * launcher, or an app registered in App Launcher. The API records any other
 * as the API.
 */
export type AppName = string

export interface ClientOptions {
  /** Prefix for every path; '' when the app is served from the API's origin or proxied. */
  baseUrl?: string
  /** The app sending the requests; the Audit log records it with each change. */
  app?: AppName
  /** A published app's version (X-PPE-App-Version), which System's error list records. */
  appVersion?: string
  /**
   * Called when a request is refused with 401: recover the sign-in (the apps
   * read the session again, or trade the refresh cookie for a session cookie,
   * as another tab may have done) and resolve true to send the request once
   * more.
   */
  renew?: () => Promise<boolean>
  /** Called on a 401 that stands, e.g. to drop the session. */
  onUnauthenticated?: () => void
  /**
   * Called when the server wants the password confirmed first (403
   * RECENT_SIGN_IN_REQUIRED): ask for it, confirm it (reauthenticate), and
   * resolve true to send the request once more.
   */
  confirmPassword?: () => Promise<boolean>
  /**
   * Sends the CSRF header (true by default). A published app on the apps
   * origin (A15) signs in by its app token, which needs none, and the
   * origin's CORS does not allow it: false there.
   */
  csrfHeader?: boolean
  fetch?: typeof fetch
}

/** The header the API requires of a cookie's unsafe requests (cmd/api csrfHeader). */
export const CSRF_HEADER = 'X-Requested-With'

/** The API's 403 message when managing users needs the password entered again. */
export const RECENT_SIGN_IN_REQUIRED = 'recent sign-in required'

type Method = 'GET' | 'POST' | 'PUT' | 'DELETE'

/**
 * How a request handles refusals. The sign-in routes answer with the cookie,
 * not the token, so their 401 neither renews nor signs out: login's is a wrong
 * password, the session's and the exchange's mean signed out, which the caller
 * handles.
 */
interface Handling {
  renew: boolean
  signOut: boolean
}
const normal: Handling = { renew: true, signOut: true }
const signInRoute: Handling = { renew: false, signOut: false }

/**
 * The file name a Content-Disposition header gives: RFC 5987's filename* (a
 * name with letters beyond ASCII), else filename quoted or bare, as Go's
 * mime.FormatMediaType writes them; "download" when there is none.
 */
export function attachmentName(header: string | null): string {
  if (!header) return 'download'
  const star = /filename\*\s*=\s*utf-8''([^;]+)/i.exec(header)
  if (star?.[1]) {
    try {
      return decodeURIComponent(star[1])
    } catch {
      // A malformed escape: fall back to the plain name.
    }
  }
  const quoted = /filename\s*=\s*"((?:[^"\\]|\\.)*)"/i.exec(header)
  if (quoted?.[1] !== undefined) return quoted[1].replace(/\\(.)/g, '$1')
  return /filename\s*=\s*([^;\s]+)/i.exec(header)?.[1] ?? 'download'
}

export function createClient(options: ClientOptions) {
  const doFetch = options.fetch ?? globalThis.fetch.bind(globalThis)
  const base = options.baseUrl ?? ''

  /**
   * Every request says it comes from a script (CSRF_HEADER), which the API
   * requires of an unsafe request signed in by the session cookie, the only
   * sign-in since A12-4c: another site's form or image cannot send it.
   */
  function authorize(headers: Record<string, string>) {
    if (options.csrfHeader !== false) headers[CSRF_HEADER] = 'fetch'
  }

  /**
   * A file the API sends. A POST (Show Document's copy) is a sensitive read:
   * a 403 asking for a recent sign-in confirms the password and tries again.
   */
  async function download(path: string, method: 'GET' | 'POST' = 'GET', body?: FormData): Promise<{ blob: Blob; filename: string }> {
    const get = async () => {
      const headers: Record<string, string> = {}
      if (options.app) headers['X-PPE-App'] = options.app
      if (options.appVersion) headers['X-PPE-App-Version'] = options.appVersion
      authorize(headers)
      try {
        return await doFetch(base + path, { method, headers, ...(body ? { body } : {}) })
      } catch (err) {
        throw new NetworkError(err)
      }
    }
    let res = await get()
    if (res.status === 401 && options.renew && (await options.renew())) res = await get()
    if (res.status === 403 && method === 'POST' && options.confirmPassword) {
      const text = await res.clone().text()
      if (errorMessage(text, 403) === RECENT_SIGN_IN_REQUIRED && (await options.confirmPassword())) res = await get()
    }
    if (!res.ok) {
      const text = await res.text()
      if (res.status === 401) options.onUnauthenticated?.()
      throw new ApiError(res.status, errorMessage(text, res.status), errorReference(text), undefined, undefined, errorDetails(text))
    }
    return { blob: await res.blob(), filename: attachmentName(res.headers.get('Content-Disposition')) }
  }

  async function send(method: Method, path: string, body: unknown): Promise<{ res: Response; text: string }> {
    const headers: Record<string, string> = { Accept: 'application/json' }
    if (options.app) headers['X-PPE-App'] = options.app
    if (options.appVersion) headers['X-PPE-App-Version'] = options.appVersion
    authorize(headers)
    // A file goes as multipart/form-data, whose boundary the browser writes.
    const form = typeof FormData !== 'undefined' && body instanceof FormData
    if (body !== undefined && !form) headers['Content-Type'] = 'application/json'
    try {
      const res = await doFetch(base + path, {
        method,
        headers,
        ...(body !== undefined ? { body: form ? body : JSON.stringify(body) } : {}),
      })
      return { res, text: res.status === 204 ? '' : await res.text() }
    } catch (err) {
      throw new NetworkError(err)
    }
  }

  async function request<T>(method: Method, path: string, body?: unknown, handling: Handling = normal): Promise<T> {
    let { res, text } = await send(method, path, body)
    if (res.status === 401 && handling.renew && options.renew && (await options.renew())) {
      ;({ res, text } = await send(method, path, body))
    }
    if (res.status === 403 && errorMessage(text, 403) === RECENT_SIGN_IN_REQUIRED && options.confirmPassword && (await options.confirmPassword())) {
      ;({ res, text } = await send(method, path, body))
    }
    if (res.status === 204) return undefined as T
    if (!res.ok) {
      if (res.status === 401 && handling.signOut) options.onUnauthenticated?.()
      throw new ApiError(res.status, errorMessage(text, res.status), errorReference(text), errorField(text, 'existing_id'), errorIndex(text), errorDetails(text))
    }
    return (text ? JSON.parse(text) : undefined) as T
  }

  const seg = encodeURIComponent

  return {
    /**
     * Sign in; the server sets the session cookie, outliving the browser with keepSignedIn.
     * When the user's roles need a second factor the answer is what comes next, and the
     * cookie is a sign-in waiting for it (totp). second_factor says this app can ask for it.
     */
    login: (email: string, password: string, keepSignedIn: boolean) =>
      request<LoginResponse | NextResponse>(
        'POST',
        '/api/v1/auth/login',
        { email, password, keep_signed_in: keepSignedIn, second_factor: true },
        signInRoute,
      ),
    /** The second factor of a sign-in waiting for it; each sets the cookie again when it finishes the sign-in. */
    totp: {
      /** Finish with the authenticator app's code, or a recovery code. 400 when it is wrong; 401 when the sign-in ended. */
      verify: (code: { code: string } | { recovery_code: string }) => request<LoginResponse>('POST', '/api/v1/auth/totp', code, signInRoute),
      /** Start setting up the authenticator app. */
      enroll: () => request<Enrollment>('POST', '/api/v1/auth/totp/enroll', undefined, signInRoute),
      /** Confirm it with a code from it, which finishes the sign-in. */
      confirm: (code: string) => request<ConfirmResponse>('POST', '/api/v1/auth/totp/confirm', { code }, signInRoute),
    },
    /** The sign-in this browser holds by its session cookie (A11-3); 401 when there is none. */
    session: () => request<SessionResponse>('GET', '/api/v1/auth/session', undefined, signInRoute),
    /** Sign out this browser: ends its sign-in and clears the cookie. */
    logout: () => request<void>('POST', '/api/v1/auth/logout', undefined, signInRoute),
    /** Confirm the password for an action that needs a recent sign-in; the server sets the cookie again. 400 when it is wrong. */
    reauthenticate: (password: string) => request<LoginResponse>('POST', '/api/v1/auth/reauth', { password }, { renew: false, signOut: true }),
    /**
     * Confirm with the authenticator app's code, or a recovery code, in place of the password: what
     * someone with a second factor gives (reauthenticate answers them 403 auth.step_up_required).
     */
    reauthenticateWithCode: (code: { code: string } | { recovery_code: string }) =>
      request<LoginResponse>('POST', '/api/v1/auth/reauth', code, { renew: false, signOut: true }),
    /** The signed-in user's devices (sign-ins), this one marked current. */
    sessions: {
      list: () => request<SignedInDevice[]>('GET', '/api/v1/auth/sessions'),
      /** Sign out one of the user's other devices. */
      end: (id: string) => request<void>('DELETE', `/api/v1/auth/sessions/${encodeURIComponent(id)}`),
      /** Sign out every device but this one. */
      endOthers: () => request<void>('DELETE', '/api/v1/auth/sessions'),
    },
    me: () => request<User>('GET', '/api/v1/users/me'),
    /** Change the signed-in user's own password; the current one must be supplied. */
    changeOwnPassword: (currentPassword: string, newPassword: string) =>
      request<void>('PUT', '/api/v1/users/me/password', { current_password: currentPassword, new_password: newPassword }),
    /** Set the signed-in user's own interface language; returns the user. */
    setOwnLanguage: (language: Language) => request<User>('PUT', '/api/v1/users/me/language', { language }),
    sizes: () => request<Sizes>('GET', '/api/v1/sizes'),
    settings: () => request<Settings>('GET', '/api/v1/settings'),
    /** Set or (empty) clear the company's name; administrators only. Returns the settings. */
    /** Set or clear the supplier's WhatsApp group; administrators only. Returns the settings. */
    updateSupplierChat: (input: SupplierChatInput) => request<Settings>('PUT', '/api/v1/settings/supplier-chat', input),
    /** Replace the SIM providers, each with its e-mail and plan, and the default one; administrators only. Returns the settings. */
    updateSimProviders: (input: SimProvidersInput) => request<Settings>('PUT', '/api/v1/settings/sim-providers', input),
    /** The templates of the emails the app prepares (mail_templates.manage). */
    mailTemplates: {
      list: () => request<MailTemplate[]>('GET', '/api/v1/mail-templates'),
      get: (key: MailTemplateKey) => request<MailTemplate>('GET', `/api/v1/mail-templates/${seg(key)}`),
      /** Saves a template's text; saving its default is Reset to Default. */
      update: (key: MailTemplateKey, input: MailText) => request<MailTemplate>('PUT', `/api/v1/mail-templates/${seg(key)}`, input),
      /** Renders unsaved text with the fields' samples; 400 names what cannot be saved. */
      preview: (key: MailTemplateKey, input: MailText) => request<MailMessage>('POST', `/api/v1/mail-templates/${seg(key)}/preview`, input),
    },
    /**
     * App Launcher, for the signed-in user (ADR 0006): the foundation's
     * launcher since A15-3c (launcherhttp), whose errors are problem+json. The
     * first four are @remisb/foundation-core's LauncherApi, which
     * LauncherScreen calls.
     */
    launcher: {
      /** The tiles the user sees (a published app's on the apps origin), their pins, and whether apps in testing are shown. */
      mine: () => request<LauncherMine>('GET', '/api/v1/launcher'),
      /** Replaces the user's pins, in order; each must be a tile they see. */
      pin: (slugs: string[]) => request<{ slugs: string[] }>('PUT', '/api/v1/launcher/pins', { slugs }),
      feedback: (input: AppFeedbackInput) => request<AppFeedback>('POST', '/api/v1/launcher/feedback', input),
      /** Keeps the channel a tester opens a published app on; 'stable' is the default. */
      chooseChannel: (slug: string, channel: string) => request<void>('PUT', `/api/v1/launcher/channels/${seg(slug)}`, { channel }),
      /** A published app's view of the launcher, by its app token (the frame's). */
      forApp: () => request<LauncherAppView>('GET', '/api/v1/launcher/app'),
    },
    /** Manage apps: App Launcher's tiles and published apps' releases; launcher.app.admin. */
    apps: {
      list: async () => (await request<{ apps: LauncherApp[] }>('GET', '/api/v1/launcher/apps')).apps,
      get: (slug: string) => request<LauncherApp>('GET', `/api/v1/launcher/apps/${seg(slug)}`),
      create: (input: NewAppInput) => request<LauncherApp>('POST', '/api/v1/launcher/apps', input),
      update: (slug: string, input: AppInput) => request<LauncherApp>('PUT', `/api/v1/launcher/apps/${seg(slug)}`, input),
      /** Puts a tile in front of another, or last; answers every tile in the new order. */
      move: async (slug: string, before: string) => (await request<{ apps: LauncherApp[] }>('POST', `/api/v1/launcher/apps/${seg(slug)}/move`, { before })).apps,
      feedback: async (slug: string) => (await request<{ feedback: AppFeedback[] }>('GET', `/api/v1/launcher/apps/${seg(slug)}/feedback`)).feedback,
      /** A published app's versions, newest first, and its channels. */
      releases: (slug: string) => request<AppReleases>('GET', `/api/v1/launcher/apps/${seg(slug)}/releases`),
      /** Points a channel at a version: promote or roll back. */
      pointChannel: (slug: string, name: string, input: ChannelInput) =>
        request<AppChannel>('PUT', `/api/v1/launcher/apps/${seg(slug)}/channels/${seg(name)}`, input),
    },
    /** The administrator's dashboard; admins only. */
    dashboard: () => request<Dashboard>('GET', '/api/v1/dashboard'),
    /** The database backups the backup agent recorded; admins only. */
    backups: () => request<BackupStatus>('GET', '/api/v1/backups'),
    /**
     * The Audit log: every recorded change, newest first, a page at a time
     * (audit.read). History is one record's changes, for whoever may open it.
     */
    audit: {
      list: (query: AuditQuery = {}) => request<AuditPage>('GET', `/api/v1/audit-events${historyQueryString(query)}`),
      get: (id: string) => request<AuditEntry>('GET', `/api/v1/audit-events/${seg(id)}`),
      history: (record: AuditRecordKind, id: string) => request<AuditEntry[]>('GET', `/api/v1/audit-events/${record}/${seg(id)}`),
      /** The seals, the latest check and the retention (audit.read). */
      integrity: () => request<AuditIntegrity>('GET', '/api/v1/audit-events/integrity'),
      /** Recomputes every seal from the events now (audit.read). */
      verify: () => request<AuditVerification>('POST', '/api/v1/audit-events/verify'),
      /** The events the filter selects as a CSV or JSON-lines file (audit.export); from and to are required. */
      export: (format: 'csv' | 'jsonl', query: AuditQuery) =>
        download(`/api/v1/audit-events/export${historyQueryString({ ...query, format } as AuditQuery)}`),
    },
    /**
     * Administration's Security screen (security.read): sign-ins and failed
     * attempts, every user's live sessions and the access review. Ending
     * someone's session takes users.manage and a recent sign-in.
     */
    security: {
      events: (query: SecurityQuery = {}) => request<SecurityPage>('GET', `/api/v1/security/events${historyQueryString(query)}`),
      sessions: () => request<LiveSession[]>('GET', '/api/v1/security/sessions'),
      endSession: (id: string) => request<void>('DELETE', `/api/v1/security/sessions/${seg(id)}`),
      /** Signs one person out on every device (users.manage, a recent sign-in). */
      endUserSessions: (userId: string) => request<void>('DELETE', `/api/v1/security/users/${seg(userId)}/sessions`),
      review: () => request<AccessReview>('GET', '/api/v1/security/access-review'),
      /** Records that the signed-in user reviewed access now; returns the review. */
      markReviewed: () => request<AccessReview>('POST', '/api/v1/security/access-review'),
    },
    /**
     * Administration's System screen (system.read): the API's status and
     * request figures, the database, and the error list.
     */
    system: {
      status: () => request<SystemStatus>('GET', '/api/v1/system/status'),
      errors: (query: ErrorQuery = {}) => request<ErrorPage>('GET', `/api/v1/system/errors${historyQueryString(query)}`),
      error: (id: string) => request<ErrorEvent>('GET', `/api/v1/system/errors/${seg(id)}`),
      /** The worker: its heartbeats and tools, jobs by kind and state, recent failures. */
      worker: () => request<WorkerStatus>('GET', '/api/v1/system/worker'),
    },
    /** Administration's Usage screen: who uses the system and how (usage.read). */
    usage: () => request<UsageReport>('GET', '/api/v1/usage'),
    /** Administration's Overview: what needs attention, of the areas the user may see (any signed-in user). */
    overview: () => request<Overview>('GET', '/api/v1/overview'),
    /** Reports an error the app caught in the browser to System's error list (any signed-in user). */
    reportError: (report: ClientErrorReport) => request<void>('POST', '/api/v1/client-errors', report),
    /** Replacements due: the whole list the dashboards show the start of (any signed-in user). */
    replacements: () => request<Dashboard['replacements']>('GET', '/api/v1/replacements'),
    /** The manager's dashboard; managers only. */
    managerDashboard: () => request<ManagerDashboard>('GET', '/api/v1/dashboard/manager'),
    /** The employee role's dashboard, for the signed-in user; that role only. */
    employeeDashboard: () => request<EmployeeDashboard>('GET', '/api/v1/dashboard/employee'),

    /** User accounts: listing needs users.read, every change users.manage. */
    users: {
      list: () => request<User[]>('GET', '/api/v1/users'),
      create: (input: UserCreateInput) => request<User>('POST', '/api/v1/users', input),
      update: (id: string, input: UserUpdateInput) => request<User>('PUT', `/api/v1/users/${seg(id)}`, input),
      /** Admin reset: replaces the password without the old one. */
      setPassword: (id: string, password: string) => request<void>('PUT', `/api/v1/users/${seg(id)}/password`, { password }),
      /** Clear the user's authenticator app (a lost phone): their sign-ins end and they set up a new one at the next. */
      resetSecondFactor: (id: string) => request<void>('DELETE', `/api/v1/users/${seg(id)}/second-factor`),
    },

    /** The permission catalogue, in display order (users.read). */
    permissions: () => request<PermissionInfo[]>('GET', '/api/v1/permissions'),

    /** Roles: reading needs users.read, every change roles.manage. */
    roles: {
      list: () => request<Role[]>('GET', '/api/v1/roles'),
      get: (id: string) => request<Role>('GET', `/api/v1/roles/${seg(id)}`),
      create: (input: RoleInput) => request<Role>('POST', '/api/v1/roles', input),
      update: (id: string, input: RoleInput) => request<Role>('PUT', `/api/v1/roles/${seg(id)}`, input),
      remove: (id: string) => request<void>('DELETE', `/api/v1/roles/${seg(id)}`),
    },

    employees: {
      /** Every live employee; status and company (an id) narrow it. */
      list: (filter: { status?: EmployeeStatus; company?: string } = {}) => {
        const q = new URLSearchParams()
        if (filter.status) q.set('status', filter.status)
        if (filter.company) q.set('company', filter.company)
        const qs = q.toString()
        return request<Employee[]>('GET', `/api/v1/employees${qs ? `?${qs}` : ''}`)
      },
      get: (id: string) => request<Employee>('GET', `/api/v1/employees/${seg(id)}`),
      search: (q: string) => request<Employee[]>('GET', `/api/v1/employees/by-name/${seg(q)}`),
      create: (input: NewEmployeeInput) => request<Employee>('POST', '/api/v1/employees', input),
      update: (id: string, input: EmployeeInput) => request<Employee>('PUT', `/api/v1/employees/${seg(id)}`, input),
      updateSizes: (id: string, input: EmployeeSizesInput) =>
        request<Employee>('PUT', `/api/v1/employees/${seg(id)}/sizes`, input),
      remove: (id: string) => request<void>('DELETE', `/api/v1/employees/${seg(id)}`),
      /** Employ, or with end_current Move to Another Company; answers with the employee and their employments. */
      employ: (id: string, input: EmployInput) =>
        request<Employee>('POST', `/api/v1/employees/${seg(id)}/employments`, input),
      /** Edit Employment: corrects a period's company and dates. */
      updateEmployment: (id: string, employmentId: string, input: EmploymentInput) =>
        request<Employee>('PUT', `/api/v1/employees/${seg(id)}/employments/${seg(employmentId)}`, input),
      /** End Employment: ended_on is the day they left. */
      endEmployment: (id: string, employmentId: string, endedOn: string) =>
        request<Employee>('POST', `/api/v1/employees/${seg(id)}/employments/${seg(employmentId)}/end`, { ended_on: endedOn }),
      /** Removes a period entered by mistake. */
      removeEmployment: (id: string, employmentId: string) =>
        request<Employee>('DELETE', `/api/v1/employees/${seg(id)}/employments/${seg(employmentId)}`),
      /** Submit for Migris: the day the documents went in; the status becomes waiting and an earlier answer is cleared. */
      submitMigris: (id: string, submittedOn: string) =>
        request<Employee>('POST', `/api/v1/employees/${seg(id)}/migris`, { submitted_on: submittedOn }),
      /** Update Migris: its answer (409 before Submit for Migris). */
      updateMigris: (id: string, input: MigrisInput) => request<Employee>('PUT', `/api/v1/employees/${seg(id)}/migris`, input),
      /** Add New Employee's check: live employees whose names are alike (employee_profiles.manage). */
      similar: (firstName: string, lastName: string, exceptId?: string) =>
        request<EmployeeMatch[]>('POST', '/api/v1/employees/similar', {
          first_name: firstName,
          last_name: lastName,
          ...(exceptId ? { except_id: exceptId } : {}),
        }),
      /** Pairs of live employees who may be one person (employees.merge). */
      possibleDuplicates: () => request<EmployeePair[]>('GET', '/api/v1/employees/possible-duplicates'),
      /** Not the Same Person: the pair stops being offered (employees.merge). */
      markDistinct: (a: string, b: string) =>
        request<void>('POST', '/api/v1/employees/distinct-pairs', { employee_a: a, employee_b: b }),
      /** Merge Employees' review: both records and what would move from the one removed. */
      mergePreview: (keepId: string, removeId: string) =>
        request<EmployeeMergePreview>('GET', `/api/v1/employees/${seg(keepId)}/merge/${seg(removeId)}`),
      /** Merge Employees: the record kept, as chosen; answers with it. */
      merge: (keepId: string, removeId: string, kept: EmployeeInput) =>
        request<Employee>('POST', `/api/v1/employees/${seg(keepId)}/merge/${seg(removeId)}`, kept),
    },

    /** Photos of an employee (JPEG or PNG, at most 10 MB); the first becomes the default. */
    employeePhotos: {
      /** The employee's photos, the default first. */
      list: (employeeId: string) => request<EmployeePhoto[]>('GET', `/api/v1/employee-photos/${seg(employeeId)}`),
      /** An AI-coloured photo says so, with how the person consented (verbal or written). */
      upload: (employeeId: string, file: File, uses: PhotoUse[] = [], ai?: { consent: 'verbal' | 'written' }) => {
        const body = new FormData()
        body.append('file', file)
        for (const u of uses) body.append('uses', u)
        if (ai) {
          body.append('ai_generated', 'true')
          body.append('consent', ai.consent)
        }
        return request<EmployeePhoto>('POST', `/api/v1/employee-photos/${seg(employeeId)}`, body)
      },
      /** The picture itself. */
      file: (employeeId: string, photoId: string) => download(`/api/v1/employee-photos/${seg(employeeId)}/${seg(photoId)}`),
      /** Replaces the photo's uses; none clears them. */
      setUses: (employeeId: string, photoId: string, uses: PhotoUse[]) =>
        request<EmployeePhoto>('PUT', `/api/v1/employee-photos/${seg(employeeId)}/${seg(photoId)}`, { uses }),
      setDefault: (employeeId: string, photoId: string) =>
        request<EmployeePhoto>('PUT', `/api/v1/employee-photos/${seg(employeeId)}/${seg(photoId)}/default`),
      remove: (employeeId: string, photoId: string) =>
        request<void>('DELETE', `/api/v1/employee-photos/${seg(employeeId)}/${seg(photoId)}`),
      /** Keeps an edited picture of the photo as a new photo, edited_from it: it takes over the original's uses and default; the original stays. */
      edit: (employeeId: string, photoId: string, file: File) => {
        const body = new FormData()
        body.append('file', file)
        return request<EmployeePhoto>('POST', `/api/v1/employee-photos/${seg(employeeId)}/${seg(photoId)}/edits`, body)
      },
    },

    /** Personnel files: identity documents (ADR 0007). */
    personnel: {
      /** Re-reads the lines and says what is wrong or already on file; writes nothing. */
      check: (input: DocumentCheckInput) => request<DocumentCheck>('POST', '/api/v1/personnel/documents/check', input),
      /** Who the document may belong to (Scan Documents' Find Employee); writes nothing. */
      match: (input: DocumentMatchInput) => request<DocumentMatch>('POST', '/api/v1/personnel/documents/match', input),
      /** Saves a reviewed document and its copies, all or none (a 409's conflict says which duplicate). */
      save: (input: IdentityDocumentInput, copies: DocumentCopies = {}) => {
        const body = new FormData()
        body.append('document', JSON.stringify(input))
        for (const [part, blob] of Object.entries(copies)) if (blob) body.append(part, blob, `${part}.jpg`)
        return request<IdentityDocument>('POST', '/api/v1/personnel/documents', body)
      },
      /** The employee's documents, current first (personnel.documents.read). */
      documents: (employeeId: string) =>
        request<IdentityDocument[]>('GET', `/api/v1/personnel/documents/by-employee/${seg(employeeId)}`),
      /** The employee's current documents' kind, state and expiry, for anyone. */
      validity: (employeeId: string) =>
        request<DocumentValidity[]>('GET', `/api/v1/personnel/documents/by-employee/${seg(employeeId)}/validity`),
      /** Show Document: the sealed fields (a recent sign-in; recorded; hide again after 60 s). */
      show: (id: string) => request<ShownDocument>('POST', `/api/v1/personnel/documents/${seg(id)}/show`, {}),
      /** Whether Make Colour Photo (AI) is offered: AI colour photos on in Settings, and a key saved. */
      colorizeAvailable: () => request<{ available: boolean }>('GET', '/api/v1/personnel/portraits/colorize'),
      /** Make Colour Photo (AI): the grey portrait in, its AI-coloured JPEG out, kept nowhere. */
      colorize: (portrait: Blob, employeeId?: string) => {
        const body = new FormData()
        body.append('portrait', portrait, 'portrait.jpg')
        if (employeeId) body.append('employee_id', employeeId)
        return download('/api/v1/personnel/portraits/colorize', 'POST', body).then((r) => r.blob)
      },
      /** One of its Document Copies, a JPEG (the same rules as show). */
      showCopy: (id: string, side: DocumentCopySide) =>
        download(`/api/v1/personnel/documents/${seg(id)}/copies/${seg(side)}/show`, 'POST'),
      setEmployeeRecord: (id: string, on: boolean) =>
        request<void>('PUT', `/api/v1/personnel/documents/${seg(id)}/employee-record`, { on }),
      remove: (id: string) => request<void>('DELETE', `/api/v1/personnel/documents/${seg(id)}`),
      /** The employee's personnel file's retention; 404 when they have none. */
      retention: (employeeId: string) => request<PersonnelRetention>('GET', `/api/v1/personnel/subjects/${seg(employeeId)}`),
      /** Mark Employment Ended (ISO date), or null to clear it. */
      setEmploymentEnded: (employeeId: string, on: string | null) =>
        request<PersonnelRetention>('PUT', `/api/v1/personnel/subjects/${seg(employeeId)}/employment-ended`, { on }),
      /** Legal Hold until a date, with a reason; null clears it. */
      setHold: (employeeId: string, until: string | null, reason = '') =>
        request<PersonnelRetention>('PUT', `/api/v1/personnel/subjects/${seg(employeeId)}/hold`, { until, reason }),
      /**
       * Kept scans (Scan Document): one person's document pages kept as a zip for a few days,
       * for the user who made them alone (personnel.documents.manage).
       */
      scans: {
        /** Keeps the pages, in order, as a zip named from meta; at most 10 JPEGs of 5 MB and 2400 px. */
        keep: (meta: ScanMetaInput, pages: Blob[]) => {
          const body = new FormData()
          body.append('scan', JSON.stringify(meta))
          pages.forEach((page, i) => body.append(`page-${i + 1}`, page, `page-${i + 1}.jpg`))
          return request<KeptScan>('POST', '/api/v1/personnel/scans', body)
        },
        /** The signed-in user's own scans not yet expired, newest first. */
        list: () => request<KeptScan[]>('GET', '/api/v1/personnel/scans'),
        /** The scan's zip and its file name (Download Archive; recorded). */
        download: (id: string) =>
          download(`/api/v1/personnel/scans/${seg(id)}/archive`).then((r) => ({ blob: r.blob, fileName: r.filename })),
        /** One page of the scan, a JPEG, n from 1 (Scans' tile, opening a scan again; not recorded). */
        page: (id: string, n: number) => download(`/api/v1/personnel/scans/${seg(id)}/pages/${n}`).then((r) => r.blob),
        remove: (id: string) => request<void>('DELETE', `/api/v1/personnel/scans/${seg(id)}`),
      },
    },

    /** Settings → AI and AI Usage (ADR 0007). */
    ai: {
      settings: () => request<AISettings>('GET', '/api/v1/settings/ai'),
      updateSettings: (input: AISettingsInput) => request<AISettings>('PUT', '/api/v1/settings/ai', input),
      /** Checked with OpenAI first; a recent sign-in. */
      setKey: (key: string) => request<AISettings>('PUT', '/api/v1/settings/ai/key', { key }),
      removeKey: () => request<AISettings>('DELETE', '/api/v1/settings/ai/key'),
      testKey: () => request<{ ok: boolean; error_code?: string }>('POST', '/api/v1/settings/ai/key/test', {}),
      report: () => request<AIUsageReport>('GET', '/api/v1/ai-usage'),
      calls: (q: AICallsQuery = {}) => request<AICall[]>('GET', `/api/v1/ai-usage/calls${historyQueryString(q)}`),
      callsCsv: (q: AICallsQuery = {}) => download(`/api/v1/ai-usage/calls.csv${historyQueryString(q)}`),
    },

    catalogue: {
      list: () => request<CatalogueItem[]>('GET', '/api/v1/catalogue'),
      listActive: () => request<CatalogueItem[]>('GET', '/api/v1/catalogue/active'),
      get: (id: string) => request<CatalogueItem>('GET', `/api/v1/catalogue/${seg(id)}`),
      /** Price and service period changes, newest first, ending with the values it was created with. */
      priceHistory: (id: string) => request<PriceEntry[]>('GET', `/api/v1/catalogue/${seg(id)}/price-history`),
      create: (input: CatalogueItemInput) => request<CatalogueItem>('POST', '/api/v1/catalogue', input),
      update: (id: string, input: CatalogueItemInput) =>
        request<CatalogueItem>('PUT', `/api/v1/catalogue/${seg(id)}`, input),
      setActive: (id: string, active: boolean) =>
        request<CatalogueItem>('POST', `/api/v1/catalogue/${seg(id)}/${active ? 'activate' : 'deactivate'}`),
      remove: (id: string) => request<void>('DELETE', `/api/v1/catalogue/${seg(id)}`),
      /** Puts the item in front of beforeId in the display order, or last for null; answers every live item in the new order. */
      move: (id: string, beforeId: string | null) =>
        request<CatalogueItem[]>('POST', `/api/v1/catalogue/${seg(id)}/move`, { before_id: beforeId }),
      /** Every picture in the item form's order, with the size group it gives its items. */
      pictures: () => request<CataloguePicture[]>('GET', '/api/v1/catalogue/pictures'),
      updatePicture: (icon: CatalogueIcon, input: CataloguePictureInput) =>
        request<CataloguePicture>('PUT', `/api/v1/catalogue/pictures/${seg(icon)}`, input),
    },

    /** The organisation's companies employees are employed by: everyone reads, companies.manage changes them. */
    companies: {
      /** The default first, then by name. */
      list: () => request<Company[]>('GET', '/api/v1/companies'),
      get: (id: string) => request<Company>('GET', `/api/v1/companies/${seg(id)}`),
      /** The first company becomes the default. */
      create: (input: CompanyInput) => request<Company>('POST', '/api/v1/companies', input),
      update: (id: string, input: CompanyInput) => request<Company>('PUT', `/api/v1/companies/${seg(id)}`, input),
      /** Make Default: the previous default stops being it. */
      makeDefault: (id: string) => request<Company>('PUT', `/api/v1/companies/${seg(id)}/default`),
      /** Refused (409) for the default and for a company employing anyone. */
      remove: (id: string) => request<void>('DELETE', `/api/v1/companies/${seg(id)}`),
    },

    /** The companies catalogue items are bought from: everyone reads, suppliers.manage changes them. */
    suppliers: {
      list: () => request<Supplier[]>('GET', '/api/v1/suppliers'),
      get: (id: string) => request<Supplier>('GET', `/api/v1/suppliers/${seg(id)}`),
      create: (input: SupplierInput) => request<Supplier>('POST', '/api/v1/suppliers', input),
      update: (id: string, input: SupplierInput) => request<Supplier>('PUT', `/api/v1/suppliers/${seg(id)}`, input),
      /** Its items keep no supplier from then on. */
      remove: (id: string) => request<void>('DELETE', `/api/v1/suppliers/${seg(id)}`),
    },

    itemSets: {
      list: () => request<ItemSet[]>('GET', '/api/v1/item-sets'),
      listActive: () => request<ItemSet[]>('GET', '/api/v1/item-sets/active'),
      get: (id: string) => request<ItemSet>('GET', `/api/v1/item-sets/${seg(id)}`),
      create: (input: ItemSetInput) => request<ItemSet>('POST', '/api/v1/item-sets', input),
      update: (id: string, input: ItemSetInput) => request<ItemSet>('PUT', `/api/v1/item-sets/${seg(id)}`, input),
      remove: (id: string) => request<void>('DELETE', `/api/v1/item-sets/${seg(id)}`),
      /** Apply Item Set: the set's lines resolved for the employee. Reads only. */
      apply: (setId: string, employeeId: string) =>
        request<Resolution>('GET', `/api/v1/item-sets/${seg(setId)}/apply/${seg(employeeId)}`),
    },

    orders: {
      /** Algorithm A for working lines. Reads only; nothing is stored. */
      resolve: (input: ResolveInput) => request<Resolution>('POST', '/api/v1/orders/resolve', input),
      /** Mark as Ordered: creates the immutable ORDERED record. */
      markAsOrdered: (input: MarkAsOrderedInput) => request<Order>('POST', '/api/v1/orders', input),
      get: (id: string) => request<Order>('GET', `/api/v1/orders/${seg(id)}`),
      /** History: stored snapshots, newest activity first. */
      list: (query: HistoryQuery = {}) => request<OrderPage>('GET', `/api/v1/orders${historyQueryString(query)}`),
      /** Open Employee Confirmation: a new link, shown once; replaces earlier unused links. */
      createConfirmationLink: (id: string) =>
        request<ConfirmationLink>('POST', `/api/v1/orders/${seg(id)}/confirmation-link`),
      /** Record a signed paper Items Given Record. Idempotent. */
      confirmPaper: (id: string) => request<OrderRecord>('POST', `/api/v1/orders/${seg(id)}/confirm-paper`),
      /** Hand-over mode: the employee ticked the confirmation text on this staff device. */
      confirmInPerson: (id: string) => request<OrderRecord>('POST', `/api/v1/orders/${seg(id)}/confirm-in-person`, { confirmed: true }),
      /** View Record / Print Record: the locked receipt. */
      record: (id: string) => request<OrderRecord>('GET', `/api/v1/orders/${seg(id)}/record`),
      /** Download PDF: the Items Given Record drawn by the API, as the Document Vault keeps it once given. */
      recordPDF: (id: string) => download(`/api/v1/orders/${seg(id)}/record.pdf`),
      /** Managers only: soft-deletes a demo or test order; it leaves History, the dashboards and its links. */
      remove: (id: string) => request<void>('DELETE', `/api/v1/orders/${seg(id)}`),
    },

    /**
     * Company Assets. SIM cards are read with sim_cards.read and changed with
     * sim_cards.manage; Equipment & Furniture read with equipment.read and
     * changed with assets.manage. Return and Mark as Not Returned act on the
     * asset's open assignment.
     */
    assets: {
      /** The register: one kind's assets, a page at a time. */
      list: (query: AssetQuery) => request<AssetPage>('GET', `/api/v1/assets${historyQueryString(query)}`),
      /** Preview PDF on SIM Cards: every card the register's filters match, in its sort, as a PDF list in the user's own language. */
      simCardsPDF: (query: SimCardsReportQuery) => download(`/api/v1/assets/sim-cards.pdf${historyQueryString(query)}`),
      /** The register's tiles and its providers. */
      summary: (kind: AssetKind) => request<AssetSummary>('GET', `/api/v1/assets/summary/${seg(kind)}`),
      /** ⌘K Search: SIM, phone or inventory numbers containing q, spaces ignored. */
      byNumber: (q: string) => request<Asset[]>('GET', `/api/v1/assets/by-number/${seg(q)}`),
      /** What an employee holds and held, open first. */
      byEmployee: (employeeId: string) => request<HeldAsset[]>('GET', `/api/v1/assets/by-employee/${seg(employeeId)}`),
      /** The next free inventory number of prefix. */
      nextNumber: (prefix: InventoryPrefix) =>
        request<{ inventory_no: string }>('GET', `/api/v1/assets/next-number/${seg(prefix)}`).then((r) => r.inventory_no),
      get: (id: string) => request<AssetDetail>('GET', `/api/v1/assets/${seg(id)}`),
      /** Add SIM / Add Asset. A number in use is a 409 whose existingId names the asset that has it. */
      create: (input: CreateAssetInput) => request<Asset>('POST', '/api/v1/assets', input),
      /** Scan SIMs' check: every problem of every card, nothing written; a problem with what the cards share is a 400. */
      checkSimCards: (input: SimBatchInput) =>
        request<{ problems: SimProblem[] }>('POST', '/api/v1/assets/sim-cards/batch/check', input).then((r) => r.problems),
      /** Scan SIMs' Add: the batch registered all or none, Not Activated; a refused card is named by its index. */
      addSimCards: (input: SimBatchInput) =>
        request<{ sims: AddedSim[] }>('POST', '/api/v1/assets/sim-cards/batch', input).then((r) => r.sims),
      /** Show PIN and PUK (sim_cards.read): recorded as asset.sim_codes_shown; 404 when the card has none. */
      showSimCodes: (id: string) => request<SimCodes>('POST', `/api/v1/assets/${seg(id)}/sim-codes/show`),
      /** Keeps a SIM card's PIN and PUK in place of any it had. */
      setSimCodes: (id: string, codes: SimCodes) => request<void>('PUT', `/api/v1/assets/${seg(id)}/sim-codes`, codes),
      /** Forgets a SIM card's PIN and PUK; 404 when it has none. */
      clearSimCodes: (id: string) => request<void>('DELETE', `/api/v1/assets/${seg(id)}/sim-codes`),
      update: (id: string, input: AssetInput) => request<Asset>('PUT', `/api/v1/assets/${seg(id)}`, input),
      /** Change Status: saved at once; never moves the card or changes its holder. */
      setStatus: (id: string, status: ConnectionStatus) =>
        request<Asset>('PUT', `/api/v1/assets/${seg(id)}/status`, { connection_status: status }),
      /** Print Form: the form Give would store, and its hash. Writes nothing. */
      previewForm: (id: string, input: AssignmentFormInput) =>
        request<AssignmentFormResult>('POST', `/api/v1/assets/${seg(id)}/assignments/preview`, input),
      give: (id: string, input: GiveAssetInput) => request<AssetAssignment>('POST', `/api/v1/assets/${seg(id)}/assignments`, input),
      /** Return; an empty date is today. */
      registerReturn: (id: string, input: { returned_date?: string; comment: string }) =>
        request<AssetAssignment>('POST', `/api/v1/assets/${seg(id)}/return`, input),
      markNotReturned: (id: string, input: { whereabouts: Whereabouts; comment: string }) =>
        request<AssetAssignment>('POST', `/api/v1/assets/${seg(id)}/not-returned`, input),
      /** Records that Print Form printed the form Give would store (asset.form_printed); changes nothing. */
      recordFormPrinted: (id: string, input: AssignmentFormInput) => request<void>('POST', `/api/v1/assets/${seg(id)}/form-printed`, input),
      /** Records that an assignment's stored form was printed again; any signed-in user. */
      recordFormReprinted: (id: string, assignmentId: string) =>
        request<void>('POST', `/api/v1/assets/${seg(id)}/assignments/${seg(assignmentId)}/form-printed`),
      /** Prepare Activation Email or Prepare Blocking Email: the SIM card's email from its mail template; nothing is sent. */
      email: (id: string, kind: SimEmailKind) => request<MailMessage>('GET', `/api/v1/assets/${seg(id)}/emails/${seg(kind)}`),
      /** Records that the email was copied (asset.activation_email_prepared, asset.blocking_email_prepared); nothing is sent. */
      recordEmail: (id: string, kind: SimEmailKind) => request<void>('POST', `/api/v1/assets/${seg(id)}/emails/${seg(kind)}/copied`),
      /** Download PDF on Give: the form Give would store, as a PDF; recorded as printed (format pdf). */
      formPDF: (id: string, input: AssignmentFormInput) => {
        const q = new URLSearchParams({ employee: input.employee_id, date: input.given_date })
        if (input.plan) q.set('plan', input.plan)
        if (input.non_return_value_cents != null) q.set('value', String(input.non_return_value_cents))
        return download(`/api/v1/assets/${seg(id)}/assignments/preview.pdf?${q.toString()}`)
      },
      /** Download PDF on an assignment: its stored form; recorded as printed (format pdf). */
      storedFormPDF: (id: string, assignmentId: string) => download(`/api/v1/assets/${seg(id)}/assignments/${seg(assignmentId)}/form.pdf`),
      /** An assignment's stored form, for reprinting. */
      form: (id: string, assignmentId: string) =>
        request<AssignmentFormResult>('GET', `/api/v1/assets/${seg(id)}/assignments/${seg(assignmentId)}/form`),
      /** Upload Signed Form: a scan or photo of the signed form (PDF, JPEG or PNG, at most 10 MB); 415 or 413 otherwise. */
      uploadSignedCopy: (id: string, assignmentId: string, file: File) => {
        const body = new FormData()
        body.append('file', file)
        return request<SignedCopy>('POST', `/api/v1/assets/${seg(id)}/assignments/${seg(assignmentId)}/signed-copies`, body)
      },
      /** One signed copy, as the file it is. */
      signedCopy: (id: string, assignmentId: string, copyId: string) =>
        download(`/api/v1/assets/${seg(id)}/assignments/${seg(assignmentId)}/signed-copies/${seg(copyId)}`),
    },

    /** Shared links (WARE-51): Share Link, Shared Links and Revoke; any signed-in user, their own links. */
    shares: {
      create: (input: ShareInput) => request<ShareCreated>('POST', '/api/v1/shares', input),
      list: () => request<Share[]>('GET', '/api/v1/shares'),
      revoke: (id: string) => request<void>('DELETE', `/api/v1/shares/${seg(id)}`),
      /** The public page's read; the token is the only credential. 410 once revoked or expired. */
      view: (token: string) => request<SharedView>('POST', '/api/v1/shares/view', { token }),
    },

    /** Qualifications (ADR 0011). */
    qualifications: {
      /** The newest published topology: the one the staff app uses (See qualifications or See the topology). */
      topology: () => request<TopologyVersion>('GET', '/api/v1/qualifications/topology'),
      /** Every version, newest first, without bodies (See the topology). */
      versions: () => request<TopologySummary[]>('GET', '/api/v1/qualifications/topology/versions'),
      /** Version n (See the topology); 404 for none. */
      version: (n: number) => request<TopologyVersion>('GET', `/api/v1/qualifications/topology/versions/${n}`),
      /** Every live person's held tags, people with none left out (See qualifications): the Employees list's compact line and filters. */
      people: () => request<QualificationHoldings[]>('GET', '/api/v1/qualifications/employees'),
      /** A person's card, with what the newest version finds in it (See qualifications). */
      card: (employeeId: string) => request<QualificationsView>('GET', `/api/v1/qualifications/employees/${seg(employeeId)}`),
      /**
       * Edit Qualifications…'s save: every choice the card holds (Manage qualifications). 400
       * `qualification.invalid` with `findings` when the newest version finds a problem.
       */
      saveCard: (employeeId: string, holdings: TopologyHolding[]) =>
        request<QualificationsView>('PUT', `/api/v1/qualifications/employees/${seg(employeeId)}`, { holdings }),
      /**
       * The one draft (slice Q5a, Manage the qualifications topology): read, Edit draft
       * (started from the newest published version when there is none), Discard draft.
       */
      draft: () => request<TopologyDraft>('GET', '/api/v1/qualifications/topology/draft'),
      startDraft: () => request<TopologyDraft>('POST', '/api/v1/qualifications/topology/draft'),
      discardDraft: () => request<void>('DELETE', '/api/v1/qualifications/topology/draft'),
      /** A group or tag saved whole in the draft, a new one when its code is new. */
      /**
       * lock is the editor's lock on the item (Q6): 409 `topology.lock_lost` when it is no longer the
       * item's; without one, 409 `topology.locked` while another editor holds the item.
       */
      saveGroup: (g: TopologyGroup, lock?: string) =>
        request<TopologyDraft>('PUT', `/api/v1/qualifications/topology/draft/groups/${seg(g.code)}${lockQuery(lock)}`, g),
      saveTag: (x: TopologyTag, lock?: string) =>
        request<TopologyDraft>('PUT', `/api/v1/qualifications/topology/draft/tags/${seg(x.code)}${lockQuery(lock)}`, x),
      /** Only an item new in the draft; a published one is retired (409 `topology.published_item`). */
      deleteGroup: (code: string, lock?: string) =>
        request<TopologyDraft>('DELETE', `/api/v1/qualifications/topology/draft/groups/${seg(code)}${lockQuery(lock)}`),
      deleteTag: (code: string, lock?: string) =>
        request<TopologyDraft>('DELETE', `/api/v1/qualifications/topology/draft/tags/${seg(code)}${lockQuery(lock)}`),
      /**
       * An item's lock (Q6): taken without `lock` (409 `topology.locked` while another editor holds it),
       * renewed with it (409 `topology.lock_lost` once taken over); given up; taken over.
       */
      lock: (kind: 'group' | 'tag', code: string, lock?: string) =>
        request<TopologyLock>('POST', `/api/v1/qualifications/topology/draft/locks/${kind}/${seg(code)}`, { lock: lock ?? null }),
      unlock: (kind: 'group' | 'tag', code: string, lock: string) =>
        request<void>('DELETE', `/api/v1/qualifications/topology/draft/locks/${kind}/${seg(code)}${lockQuery(lock)}`),
      takeOver: (kind: 'group' | 'tag', code: string) =>
        request<TopologyLock>('POST', `/api/v1/qualifications/topology/draft/locks/${kind}/${seg(code)}/take-over`),
      /**
       * Publish the draft as last read (`seen`, its updated_at): 409 `topology.draft_changed`
       * when it changed since; 400 `topology.not_publishable` with `topologyProblems`.
       */
      publish: (seen: string) => request<TopologyVersion>('POST', '/api/v1/qualifications/topology/draft/publish', { seen }),
      /** Where groups sit on the canvas, by group code (Q5b): no change of the rules, nor of the draft's updated_at. */
      saveLayout: (places: Record<string, { x: number; y: number }>) =>
        request<TopologyDraft>('PUT', '/api/v1/qualifications/topology/draft/layout', places),
    },

    /** Document templates (Administration, document_templates.manage). */
    documentTemplates: {
      list: () => request<DocumentTemplate[]>('GET', '/api/v1/document-templates'),
      /** The fields the app fills in and the types a template may be for. */
      fields: () => request<TemplateFields>('GET', '/api/v1/document-templates/fields'),
      create: (input: { type: string; name: string; language: TemplateLanguage }) => request<DocumentTemplate>('POST', '/api/v1/document-templates', input),
      get: (id: string) => request<DocumentTemplate>('GET', `/api/v1/document-templates/${seg(id)}`),
      update: (id: string, input: { name: string; language: TemplateLanguage }) => request<DocumentTemplate>('PUT', `/api/v1/document-templates/${seg(id)}`, input),
      saveDraft: (id: string, body: TemplateBody | DocxTemplateBody, asked: AskedField[]) =>
        request<DocumentTemplate>('PUT', `/api/v1/document-templates/${seg(id)}/draft`, { body, asked }),
      /** Upload DOCX Template: the Word document becomes the draft, with the asked fields; 400 for a field it does not know, 415 for another file. */
      uploadDocx: (id: string, file: File, asked: AskedField[]) => {
        const body = new FormData()
        body.append('asked', JSON.stringify(asked))
        body.append('file', file)
        return request<DocumentTemplate>('POST', `/api/v1/document-templates/${seg(id)}/draft/docx`, body)
      },
      /** A DOCX version's file, as uploaded. */
      docx: (id: string, version: number) => download(`/api/v1/document-templates/${seg(id)}/versions/${version}/docx`),
      /** Publish: the draft becomes the version Generate uses, never to change; 400 without {{document.number}}. */
      publish: (id: string) => request<DocumentTemplate>('POST', `/api/v1/document-templates/${seg(id)}/publish`),
      retire: (id: string) => request<DocumentTemplate>('POST', `/api/v1/document-templates/${seg(id)}/retire`),
      /** A body as edited, drawn by the API with the fields' samples. */
      preview: (input: { body: TemplateBody; asked: AskedField[]; language: TemplateLanguage; name: string }) =>
        request<PdfAnswer>('POST', '/api/v1/document-templates/preview', input),
    },

    /** Document Vault (ADR 0008): typed documents, their versions and links, and search. */
    vault: {
      /** The document types the reader may see. */
      types: () => request<VaultType[]>('GET', '/api/v1/vault/types'),
      /** A page of documents; a POST, so a name searched for is never in a URL. */
      search: (query: VaultQuery) => request<VaultPage>('POST', '/api/v1/vault/search', query),
      /** The documents linked to a subject, newest first. */
      bySubject: (kind: VaultSubjectKind, id: string) => request<VaultHit[]>('GET', `/api/v1/vault/by-subject/${seg(kind)}/${seg(id)}`),
      get: (id: string) => request<VaultDocument>('GET', `/api/v1/vault/documents/${seg(id)}`),
      /** Upload Document…: the file and its details; 413, 415 or 503 for a file the API will not keep. */
      upload: (type: string, details: VaultDetails, file: File, note = '') => {
        const body = new FormData()
        body.append('document', JSON.stringify({ type, ...details, note }))
        body.append('file', file)
        return request<VaultDocument>('POST', '/api/v1/vault/documents', body)
      },
      update: (id: string, details: VaultDetails) => request<VaultDocument>('PUT', `/api/v1/vault/documents/${seg(id)}`, details),
      remove: (id: string) => request<void>('DELETE', `/api/v1/vault/documents/${seg(id)}`),
      /** Add Version: a newer file of the document. */
      addVersion: (id: string, file: File, note = '') => {
        const body = new FormData()
        if (note) body.append('document', JSON.stringify({ note }))
        body.append('file', file)
        return request<VaultDocument>('POST', `/api/v1/vault/documents/${seg(id)}/versions`, body)
      },
      /** Read Again: the worker reads the version's file for search once more (the document's manage permission). */
      readAgain: (id: string, version: number) =>
        request<VaultDocument>('POST', `/api/v1/vault/documents/${seg(id)}/versions/${version}/read-again`),
      /** Verify: an archived document checked against its source's snapshot, hashed again, and its file against its hash. */
      verify: (id: string) => request<VaultVerification>('GET', `/api/v1/vault/documents/${seg(id)}/verify`),
      /** A version's file, as the file it is. */
      file: (id: string, version: number) => download(`/api/v1/vault/documents/${seg(id)}/versions/${version}/file`),
      /** A sealed document's file: a POST that asks Confirm your password when the sign-in is not recent, and is recorded. */
      openSealed: (id: string, version: number) => download(`/api/v1/vault/documents/${seg(id)}/versions/${version}/file`, 'POST'),
      /** The published templates Generate Document… offers: those of the types the user may change. */
      templates: () => request<GeneratableTemplate[]>('GET', '/api/v1/vault/templates'),
      /** Generate Document…'s preview: the PDF, PREVIEW in its footer, and the hash Generate needs. */
      generatePreview: (input: GenerateInput) => request<PdfAnswer | RenderAnswer>('POST', '/api/v1/vault/generate/preview', input),
      /** Generate: 409 when a value changed since the preview. */
      generate: (input: GenerateInput) => request<VaultDocument | RenderAnswer>('POST', '/api/v1/vault/generate', input),
      /** A DOCX template's render: pending, then its PDF or the document made from it (422 when it could not be converted). */
      render: (id: string) => request<RenderAnswer>('GET', `/api/v1/vault/renders/${seg(id)}`),
      /** Legal Hold until a day, with its reason; null clears it. */
      setHold: (id: string, holdUntil: string | null, holdReason = '') =>
        request<VaultDocument>('PUT', `/api/v1/vault/documents/${seg(id)}/hold`, { hold_until: holdUntil, hold_reason: holdReason }),
    },

    /** Public, token-only routes for the employee's confirmation page. */
    confirmations: {
      view: (token: string) => request<OrderRecord>('POST', '/api/v1/confirmations/view', { token }),
      confirm: (token: string) =>
        request<OrderRecord>('POST', '/api/v1/confirmations/confirm', { token, confirmed: true }),
    },
  }
}

export type Client = ReturnType<typeof createClient>

/** The query string for a list's filters (Orders, the Audit log, Security), with empty filters left out. */
export function historyQueryString(query: HistoryQuery | AuditQuery | SecurityQuery | ErrorQuery | AssetQuery | SimCardsReportQuery | AICallsQuery): string {
  const params = new URLSearchParams()
  for (const [k, v] of Object.entries(query)) {
    if (v !== undefined && v !== '') params.set(k, String(v))
  }
  const s = params.toString()
  return s ? `?${s}` : ''
}

function errorReference(text: string): string | undefined {
  return errorField(text, 'reference')
}

/** A string field of an error body, such as its reference or the existing record a conflict is with. */
function errorField(text: string, key: 'reference' | 'existing_id'): string | undefined {
  try {
    const parsed: unknown = JSON.parse(text)
    const v = typeof parsed === 'object' && parsed !== null ? (parsed as Record<string, unknown>)[key] : undefined
    return typeof v === 'string' && v !== '' ? v : undefined
  } catch {
    return undefined
  }
}

/** The ?lock= a save of the draft's item presents (Q6). */
function lockQuery(lock: string | undefined): string {
  return lock ? `?lock=${encodeURIComponent(lock)}` : ''
}

/** An error's stable code, and a refused identity document's conflict (document_on_file, other_employee) and MRZ problems. */
function errorDetails(text: string): { conflict?: string; problems?: MrzIssue[]; findings?: TopologyFinding[]; topologyProblems?: TopologyProblem[]; code?: string } {
  try {
    const parsed = JSON.parse(text) as { conflict?: unknown; problems?: unknown; findings?: unknown; topology_problems?: unknown; code?: unknown }
    const out: { conflict?: string; problems?: MrzIssue[]; findings?: TopologyFinding[]; topologyProblems?: TopologyProblem[]; code?: string } = {}
    if (Array.isArray(parsed.topology_problems)) out.topologyProblems = parsed.topology_problems as TopologyProblem[]
    if (typeof parsed.code === 'string' && parsed.code !== '') out.code = parsed.code
    if (typeof parsed.conflict === 'string') out.conflict = parsed.conflict
    if (Array.isArray(parsed.problems)) out.problems = parsed.problems as MrzIssue[]
    if (Array.isArray(parsed.findings)) out.findings = parsed.findings as TopologyFinding[]
    return out
  } catch {
    return {}
  }
}

function errorIndex(text: string): number | undefined {
  try {
    const parsed: unknown = JSON.parse(text)
    const v = typeof parsed === 'object' && parsed !== null ? (parsed as Record<string, unknown>).index : undefined
    return typeof v === 'number' ? v : undefined
  } catch {
    return undefined
  }
}

/**
 * An error answer's text: PPE's {"error": …}, or a problem's (RFC 9457,
 * application/problem+json: the foundation's modules, App Launcher's routes
 * since A15-3c) detail, else its title.
 */
function errorMessage(text: string, status: number): string {
  try {
    const parsed: unknown = JSON.parse(text)
    if (typeof parsed === 'object' && parsed !== null) {
      const body = parsed as { error?: unknown; detail?: unknown; title?: unknown }
      if (typeof body.error === 'string') return body.error
      if (typeof body.detail === 'string' && body.detail !== '') return body.detail
      if (typeof body.title === 'string' && body.title !== '') return body.title
    }
  } catch {
    // muxstack's auth middleware answers 401/403 in plain text.
  }
  return text.trim() || `Request failed with status ${status}`
}
