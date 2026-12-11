# C4 model

The whole of PPE-next2 in the [C4 model](https://c4model.com)'s levels, from the system in its
surroundings down to the Go packages, the web packages and the remisb module it is built on, the
foundation (`github.com/remisb/foundation`: sign-in, roles, App Launcher and more), beside three
remisb libraries (muxstack, pdf-mini, dbbackup).
The same diagrams as a page are [c4-model.html](c4-model.html).

Drawn from the code on 2026-12-09: `docker-compose.prod.yml`, `deploy/Caddyfile`, the
`package.json` of every web app and package, and `go list` of `./cmd/...` and `./internal/...`
(the tables at the end). What each piece does is in [project-map.md](../project-map.md); why it is
divided so is the [context map](context-map.md) and the [ADRs](README.md). When a package, app,
container or module is added or removed, update the diagram and its table here.

The diagrams are Mermaid flowcharts in C4's notation (C4 prescribes the levels, not a drawing
tool; Mermaid's own `C4Context` blocks cannot lay out this many elements). Arrows point from the
user of something to what it uses, and say how.

| Colour | C4 element |
| --- | --- |
| Dark blue | Person |
| Blue | The software system, or a container in it |
| Light blue | A component (a Go package, a web package or app) |
| Grey | An external system, or a module or library from outside this repository |

- [Level 1: System context](#level-1-system-context)
- [Level 2: Containers](#level-2-containers)
- [Level 3: Components of the API](#level-3-components-of-the-api)
- [Level 3: Components of the worker and the upkeep](#level-3-components-of-the-worker-and-the-upkeep)
- [Level 3: Components of the web apps](#level-3-components-of-the-web-apps)
- [Level 3: App Launcher and the foundation](#level-3-app-launcher-and-the-foundation)
- [Tables: every edge](#tables-every-edge)

## Level 1: System context

Who uses PPE-next2 and what it talks to. Mail and WhatsApp are opened by the user's browser
(`mailto:` and a group link); nothing is ever sent from the app.

```mermaid
flowchart TB
  admin["Administrator<br/>[Person]<br/>Users, roles, settings, apps, system"]:::person
  manager["Manager<br/>[Person]<br/>Orders workwear, gives assets,<br/>keeps employee records and documents"]:::person
  employee["Employee<br/>[Person]<br/>Sees own orders, confirms receipt"]:::person
  tester["Tester<br/>[Person]<br/>Tries apps in testing<br/>on Beta and Preview"]:::person
  visitor["Link holder<br/>[Person, signed out]<br/>Opens a confirmation link<br/>or a Share Link"]:::person

  ppe["PPE-next2<br/>[Software system]<br/>Workwear orders, Company Assets, Document Vault,<br/>Personnel files and App Launcher for one organisation"]:::system

  tsa["DigiCert TSA<br/>[External system]<br/>RFC 3161 timestamps"]:::external
  openai["OpenAI API<br/>[External system]<br/>Image edit for the AI colour photo"]:::external
  spaces["DigitalOcean Spaces<br/>[External system]<br/>Private bucket for files;<br/>optional backup target"]:::external
  insights["DigitalOcean Insights<br/>[External system]<br/>Uptime check, droplet alerts"]:::external
  mailapp["User's mail app<br/>[External system]<br/>Activation and blocking emails"]:::external
  whatsapp["WhatsApp<br/>[External system]<br/>The supplier's group"]:::external
  crew["PPE Crew<br/>[External system]<br/>Sibling site, a launcher tile"]:::external
  github["GitHub remisb<br/>[External system]<br/>Modules required at a tag"]:::external

  admin -->|"Administration, staff app<br/>HTTPS"| ppe
  manager -->|"Staff app, published apps<br/>HTTPS"| ppe
  employee -->|"Employee Dashboard,<br/>confirmation link"| ppe
  tester -->|"Show apps in testing"| ppe
  visitor -->|"/confirm and /shared pages"| ppe
  ppe -->|"seals the audit log daily"| tsa
  ppe -->|"with the person's consent"| openai
  ppe -->|"S3 API"| spaces
  insights -->|"polls /ready"| ppe
  ppe -.->|"mailto: link"| mailapp
  ppe -.->|"group link, Copy for WhatsApp"| whatsapp
  ppe -.->|"linked tile"| crew
  github -.->|"foundation, dbbackup, pdf-mini,<br/>muxstack at build"| ppe

  classDef person fill:#08427b,stroke:#052e56,color:#ffffff
  classDef system fill:#1168bd,stroke:#0b4884,color:#ffffff
  classDef external fill:#8b8b8b,stroke:#6b6b6b,color:#ffffff
```

## Level 2: Containers

What runs on the droplet (`docker-compose.prod.yml`) and in the browser. The staff app,
Administration and App Launcher are on one origin, so one sign-in (the session cookie) serves them
all. The published apps are on an origin of their own (`API_APPS_URL`, apps.gavort.nl): the API
serves their pages and files there from the files store, and they sign in by an app token their
user's session hands over. The `api` image is also the command line: `-worker`, `-publish-app`,
`-prune-apps`, `-import-sims`, `-vault-backfill`, `-vault-reindex`, `-rewrap`, `-reseal-sim-codes`,
`-reset-second-factor`, `-seed-admin`, `-seed-demo`, `-healthcheck`.

```mermaid
flowchart TB
  people["Staff, employees, testers,<br/>link holders<br/>[Person]"]:::person

  subgraph browser["The user's browser"]
    subgraph staff["Staff origin: workwear.gavort.nl"]
      workwear["Staff app: workwear<br/>[React SPA, at /]<br/>Orders, Employees, Catalogue,<br/>Company Assets, Document Vault"]:::container
      adminapp["Administration: admin<br/>[React SPA, at /admin/]<br/>Users, roles, audit, security,<br/>system, settings, Manage apps"]:::container
      launcherapp["App Launcher: launcher<br/>[React SPA, at /apps/]<br/>Tiles, pins, versions"]:::container
    end
    subgraph appsorigin["Apps origin: apps.gavort.nl"]
      published["Published apps<br/>[React SPAs, versioned, at /slug/]<br/>sim-scan, docs-import, docs-scan"]:::container
    end
  end

  subgraph droplet["DigitalOcean droplet: docker compose"]
    caddy["caddy<br/>[Container: Caddy, web image]<br/>TLS on both origins; serves the staff SPAs;<br/>proxies the API and the apps origin"]:::container
    api["api<br/>[Container: Go, cmd/api]<br/>REST /api/v1, sign-in, permissions,<br/>domains, the apps origin's pages,<br/>hourly upkeep; the CLI"]:::container
    worker["docworker<br/>[Container: Go, api -worker]<br/>Outbox jobs: text and OCR,<br/>archive PDFs, DOCX to PDF"]:::container
    backup["backup<br/>[Container: dbbackup agent]<br/>Scheduled pg_dump"]:::container
    migrate["migrate<br/>[Container: one-shot, psql]<br/>Applies internal/db/migrations"]:::container
    db[("db<br/>[Container: Postgres 18]<br/>Schemas public, access, identity,<br/>launcher, links, outbox,<br/>personnel, vault")]:::container
    vbak[("backups<br/>[Volume]<br/>Dumps")]:::store
  end

  spaces["DigitalOcean Spaces<br/>[External system]"]:::external
  tsa["DigiCert TSA<br/>[External system]"]:::external
  openai["OpenAI API<br/>[External system]"]:::external
  insights["DigitalOcean Insights<br/>[External system]"]:::external

  people -->|"HTTPS"| caddy
  caddy -->|"serves the builds"| staff
  staff -->|"JSON /api/v1, session cookie,<br/>X-PPE-App, via caddy"| api
  published -->|"JSON /api/v1 on the staff origin,<br/>app token, CORS, via caddy"| api
  api -->|"pages and files, via caddy"| published
  caddy -->|"reverse proxy /api/;<br/>the apps origin whole"| api
  api -->|"pgx, role ppe_app"| db
  worker -->|"claims outbox.jobs, pgx"| db
  backup -->|"pg_dump, dbbackup_runs"| db
  backup -->|"writes"| vbak
  migrate -->|"owner role"| db
  api -->|"files, published builds, S3"| spaces
  worker -->|"files, S3"| spaces
  backup -.->|"optional target"| spaces
  api -->|"RFC 3161"| tsa
  api -->|"HTTPS"| openai
  insights -->|"GET /ready"| caddy

  classDef person fill:#08427b,stroke:#052e56,color:#ffffff
  classDef container fill:#438dd5,stroke:#2e6295,color:#ffffff
  classDef store fill:#438dd5,stroke:#2e6295,color:#ffffff,stroke-dasharray:3 3
  classDef external fill:#8b8b8b,stroke:#6b6b6b,color:#ffffff
```

## Level 3: Components of the API

Every Go package of `cmd/api` and `internal/`, grouped by the bounded context it belongs to
([context map](context-map.md)). An arrow between two groups means some package in one imports
some package in the other; the exact imports are in the [Go table](#go-packages). `cmd/api`
imports nearly every package, wires them through ports and adapters (`checkers.go`,
`wire_vault.go`) and alone speaks HTTP; the domains know no HTTP and no other domain's
tables. Sign-in and roles are the foundation's `identity` and `access`, bound to PPE by
`platform/ppeidentity`, `platform/identitykeys` and `domain/role`; App Launcher is the
foundation's `launcher`; every error is the foundation's `kit/apperr`.

```mermaid
flowchart TB
  subgraph http["cmd/api: HTTP, wiring and the command line"]
    direction LR
    router["Router and sign-in<br/>[Go: router.go, http.go, authn.go, auth-cookie.go,<br/>authz.go, identity.go]<br/>Routes, each with its permission; the session cookie,<br/>or an app token from the apps origin"]:::component
    routes["Route handlers<br/>[Go: *-routes.go]<br/>JSON per domain; the only code that speaks HTTP"]:::component
    adapters["Adapters<br/>[Go: checkers.go, wire_vault.go]<br/>Fill the domains' ports with other domains' services"]:::component
    launcherwire["App Launcher's host<br/>[Go: launcher.go, apps-origin.go,<br/>apps-routes.go, publish-app.go]"]:::component
    jobsgo["Background<br/>[Go: jobs.go, worker.go]<br/>Upkeep tasks, outbox handlers"]:::component
    cli["Server and subcommands<br/>[Go: main.go, config.go, import-sims.go,<br/>vault-backfill.go, reset-second-factor.go, seed-demo.go]"]:::component
  end

  iam["Users and sign-in<br/>[Go packages]<br/>domain/user · domain/role · security<br/>platform/ppeidentity · platform/identitykeys<br/>platform/authz"]:::component
  ww["Workwear and people<br/>[Go packages]<br/>domain/employee · employeephoto · company<br/>catalogue · supplier · itemset · size · order<br/>dashboard · share · settings · mailtemplate"]:::component
  assets["Company Assets<br/>[Go package]<br/>domain/asset: SIM cards, equipment"]:::component
  vault["Document Vault<br/>[Go packages]<br/>vault · vault/document · vault/template<br/>vault/docx · vault/extract"]:::component
  personnel["Personnel files, sensitive<br/>[Go packages]<br/>personnel/document · personnel/scan<br/>personnel/mrz · personnel/colour · aiusage"]:::component
  print["Printed documents<br/>[Go packages]<br/>docpdf · formpdf · recordpdf<br/>registerpdf · pdffonts"]:::component
  ops["Administration and operations<br/>[Go packages]<br/>audit · tsa · system · monitor<br/>overview · usage · domain/backup"]:::component
  platform["Platform, knows no domain<br/>[Go packages]<br/>outbox · files · sealbox · platform/sealedtable<br/>platform/errtext · placeholder · email · db"]:::component

  foundation["foundation<br/>[remisb module]<br/>identity · access · keys · links · files<br/>httpx · kit · kit/apperr · retention · jobs"]:::external
  flauncher["foundation's launcher<br/>[remisb module]<br/>launcher · launcherpg · launcherhttp"]:::external
  libs["Libraries<br/>[remisb modules]<br/>muxstack/middleware · pdf-mini · dbbackup"]:::external
  pg[("Postgres<br/>[Container]")]:::container

  http -->|"calls services"| iam
  http -->|"calls services"| ww
  http -->|"calls services"| assets
  http -->|"calls services"| vault
  http -->|"calls services"| personnel
  http -->|"calls services"| ops
  http -->|"draws PDFs"| print
  http -->|"db, outbox, files, sealing"| platform
  http -->|"mounts routes, apps origin"| flauncher
  http -->|"identity, access, links,<br/>upkeep runner, kit"| foundation
  http -->|"middleware"| libs
  ww -->|"field masks, prices"| iam
  ww -->|"employee reads MRZ names"| personnel
  assets -->|"kinds' access"| iam
  vault -->|"labels' access"| iam
  vault -->|"vault/document draws PDFs"| print
  print -->|"docpdf reads templates"| vault
  print -->|"form, register"| assets
  print -->|"Items Given Record"| ww
  iam -->|"records changes"| ops
  ww -->|"records changes"| ops
  assets -->|"records changes"| ops
  vault -->|"records changes"| ops
  personnel -->|"records changes"| ops
  iam -->|"email, sealing"| platform
  vault -->|"outbox, files, sealing"| platform
  personnel -->|"sealing"| platform
  assets -->|"files, sealing"| platform
  ww -->|"files, placeholders, email"| platform
  iam -->|"identity, access, keys,<br/>links, kit, errors"| foundation
  ww -->|"links, kit, errors"| foundation
  assets -->|"kit, errors"| foundation
  vault -->|"retention, kit, errors"| foundation
  personnel -->|"retention, errors"| foundation
  ops -->|"kit.Auditor, errors"| foundation
  platform -->|"errtext reads apperr"| foundation
  flauncher -->|"kit, files, httpx"| foundation
  print -->|"pdf-mini"| libs
  ops -->|"dbbackup's runs"| libs
  http -->|"pgx, role ppe_app"| pg
  flauncher -->|"schema launcher"| pg
  foundation -->|"schemas identity,<br/>access, links"| pg

  classDef component fill:#85bbf0,stroke:#5d82a8,color:#0b2136
  classDef container fill:#438dd5,stroke:#2e6295,color:#ffffff
  classDef external fill:#8b8b8b,stroke:#6b6b6b,color:#ffffff
```

## Level 3: Components of the worker and the upkeep

Two pieces of work run outside a request. A change writes an **outbox** job in its own
transaction and the `docworker` runs it; the **hourly upkeep** runs in the API or the worker
(`API_UPKEEP`), one process at a time.

```mermaid
flowchart LR
  subgraph writers["api: services that queue work"]
    direction TB
    vup["vault/document<br/>upload, Read Again, Generate"]:::component
    give["asset Give, order confirmation<br/>Archiver after commit"]:::component
  end

  jobs[("outbox.jobs<br/>[Postgres table]")]:::container

  subgraph worker["docworker: api -worker"]
    direction TB
    claim["outbox worker<br/>[Go, internal/outbox]<br/>FOR UPDATE SKIP LOCKED, lease,<br/>back-off, heartbeat in outbox.workers"]:::component
    h1["vault.extract_text<br/>[handler]<br/>vault/extract"]:::component
    h2["vault.archive<br/>[handler]<br/>Records port: formpdf, recordpdf"]:::component
    h3["vault.render_docx<br/>[handler]<br/>docx.Converter"]:::component
  end

  subgraph tools["Tools in the docworker image (Debian)"]
    direction TB
    poppler["Poppler<br/>pdftotext, pdftoppm"]:::external
    tesseract["Tesseract<br/>eng, lit, rus, osd"]:::external
    soffice["LibreOffice<br/>soffice"]:::external
  end

  subgraph upkeep["Hourly upkeep: foundation jobs, an advisory lock, runs in upkeep_runs"]
    direction TB
    t1["security events purge<br/>app codes purge<br/>published apps prune<br/>error list purge<br/>database size sample<br/>usage activity purge<br/>data quality sample"]:::component
    t2["audit sealing<br/>audit timestamping<br/>audit purge<br/>audit verification"]:::component
    t3["personnel files shredding<br/>kept scans purge<br/>shared links erasing"]:::component
    t4["document shredding<br/>render purge<br/>outbox purge<br/>archive sweep<br/>document link names"]:::component
  end

  vup -->|"insert in the change's transaction"| jobs
  give -->|"queue vault.archive"| jobs
  claim -->|"claim, finish, retry"| jobs
  claim --> h1
  claim --> h2
  claim --> h3
  h1 --> poppler
  h1 --> tesseract
  h3 --> soffice
  t2 -->|"timestamps"| tsa["DigiCert TSA<br/>[External system]"]:::external

  classDef component fill:#85bbf0,stroke:#5d82a8,color:#0b2136
  classDef container fill:#438dd5,stroke:#2e6295,color:#ffffff
  classDef external fill:#8b8b8b,stroke:#6b6b6b,color:#ffffff
```

## Level 3: Components of the web apps

The pnpm workspace `web/`: six apps and twelve `@ppe/*` packages. Every app uses the six shared
packages in the middle row; the arrows show what each app adds and what the packages use. All of
it reaches the API through `@ppe/api-client`. The published apps are served on the apps origin; a
new one starts from `web/templates/published-app` (`make new-app`). `@remisb/foundation-core` and
`@remisb/foundation-react` are installed from the foundation at its tag.

```mermaid
flowchart TB
  subgraph apps["Apps"]
    direction LR
    workwear["workwear<br/>[React app]<br/>Staff app, at /"]:::component
    adminapp["admin<br/>[React app]<br/>Administration, at /admin/"]:::component
    launcherapp["launcher<br/>[React app]<br/>App Launcher, at /apps/"]:::component
    simscan["sim-scan<br/>[Published app]<br/>Scan SIMs"]:::component
    docsimport["docs-import<br/>[Published app]<br/>Import Documents"]:::component
    docsscan["docs-scan<br/>[Published app]<br/>Scan Documents"]:::component
  end

  subgraph shared["Used by every app"]
    direction LR
    appshell["@ppe/app-shell<br/>sign-in, session, frame,<br/>app token on the apps origin"]:::component
    launcherpkg["@ppe/launcher<br/>Apps entry, SignedIn, AppFrame,<br/>channels, published apps"]:::component
    ui["@ppe/ui<br/>components, charts, export"]:::component
    routing["@ppe/routing<br/>bases, filesBase"]:::component
    i18n["@ppe/i18n<br/>EN, LT, RU"]:::component
    apiclient["@ppe/api-client<br/>types, client, app slugs, audit events"]:::component
  end

  subgraph feature["Feature packages"]
    direction LR
    audit["@ppe/audit<br/>Changes, Audit log"]:::component
    backups["@ppe/backups"]:::component
    simscanpkg["@ppe/sim-scan<br/>rules, readers, review list"]:::component
    iddocs["@ppe/id-docs<br/>flow, scan, corners, printed"]:::component
    mrz["@ppe/mrz<br/>MRZ reader"]:::component
    scankit["@ppe/scan-kit<br/>camera, workers, perspective"]:::component
  end

  subgraph extweb["Libraries from outside the workspace"]
    direction LR
    fcore["@remisb/foundation-core<br/>[foundation npm]"]:::external
    freact["@remisb/foundation-react<br/>[foundation npm]"]:::external
    uisdk["@ui-sdk/core, @ui-sdk/react,<br/>@base-ui/react, Tailwind"]:::external
    ocr["tesseract.js, zxing-wasm"]:::external
  end

  api["API<br/>[Container: Go]<br/>/api/v1 via caddy"]:::container

  apps -->|"every app"| shared
  workwear --> audit
  workwear --> backups
  adminapp --> audit
  adminapp --> backups
  launcherapp --> fcore
  launcherapp --> freact
  simscan --> simscanpkg
  simscan --> scankit
  docsimport --> iddocs
  docsimport --> mrz
  docsimport --> scankit
  docsscan --> iddocs
  docsscan --> mrz
  docsscan --> scankit
  launcherpkg --> appshell
  launcherpkg --> fcore
  launcherpkg --> freact
  appshell --> ui
  appshell --> routing
  appshell -->|"createAppClient"| fcore
  ui --> i18n
  ui --> apiclient
  ui --> uisdk
  audit --> ui
  backups --> ui
  simscanpkg --> scankit
  iddocs --> mrz
  iddocs --> routing
  mrz --> scankit
  scankit --> ui
  scankit --> ocr
  apiclient -->|"JSON over HTTPS"| api

  classDef component fill:#85bbf0,stroke:#5d82a8,color:#0b2136
  classDef container fill:#438dd5,stroke:#2e6295,color:#ffffff
  classDef external fill:#8b8b8b,stroke:#6b6b6b,color:#ffffff
```

## Level 3: App Launcher and the foundation

Where PPE-next2 ends and the foundation begins. `github.com/remisb/foundation` is a private
repository required at a tag (v0.20.1); its two npm packages are installed from it at a tag too
(v0.21.0, for App Launcher's square tiles, WARE-64; the Go module stays at v0.20.1 until PPE takes A16).
App Launcher is the foundation's `launcher` since A15-3c; `github.com/remisb/applauncher`, which it
replaced, was retired in A15-5 (the status of [ADR 0009](adr/0009-app-launcher-as-a-reusable-module.md)).
The modules never read PPE's tables: PPE gives them what they need through the ports it implements,
in `cmd/api` and `internal/platform`. Schema `launcher` (migration 0083) is the module's SQL, kept
equal to launcherpg's by `TestPostgresLauncherSchemaIsTheModules`; schemas `access`, `identity` and
`links` (0077, 0079, 0082) are kept equal to their modules' by its three siblings in `cmd/api`.

```mermaid
flowchart TB
  subgraph ppe["PPE-next2: this repository"]
    direction TB
    subgraph ppego["Go"]
      direction LR
      main["cmd/api main.go<br/>wiring: launcherpg.New, identitypg.New,<br/>linkspg.New, files.Open"]:::component
      ports["Ports PPE implements: cmd/api launcher.go<br/>launcherConfig: languages, groups, icons, apps origin<br/>launcherSpecs: the tiles as kit.AppSpec<br/>newLauncher: launcher.Deps with access,<br/>audit.Auditor, launcherUserNames, the files store<br/>launcherApps: identity.Apps<br/>registerLauncherRoutes: on httpx, by policy"]:::component
      appsgo["cmd/api apps-origin.go, apps-routes.go,<br/>publish-app.go<br/>appsPolicies, app tokens, publish, prune"]:::component
      signin["cmd/api identity.go, authn.go<br/>platform/ppeidentity, platform/identitykeys<br/>identity's config, links, key ring"]:::component
      roles["domain/role<br/>NewAccess, Grants: roles in access"]:::component
      jobsgo["cmd/api jobs.go<br/>upkeep tasks"]:::component
      authz["platform/authz<br/>the domains' default and<br/>their tests' Authorizer"]:::component
      tokens["order, share<br/>confirmation and Share Link tokens"]:::component
      hashers["order, asset, vault/template,<br/>vault/document<br/>kit.Hash, kit.Encode"]:::component
      askers["asset, catalogue, employee,<br/>vault/document<br/>kit.Principal to the Authorizer"]:::component
      retainers["vault/document, personnel/document<br/>when a document is due"]:::component
      errs["every domain, platform/errtext<br/>errors and their text"]:::component
      mig["internal/db migrations<br/>0077 access, 0079 identity,<br/>0082 links, 0083 launcher"]:::component
    end
    subgraph ppeweb["Web and deploy"]
      direction LR
      launcherapp["web/apps/launcher"]:::component
      ppelauncher["@ppe/launcher<br/>binds the launcher to this site"]:::component
      appshell["@ppe/app-shell<br/>TokenApiProvider on the apps origin"]:::component
      caddyfile["deploy/Caddyfile<br/>/apps/ files; the apps origin<br/>proxied to the API whole"]:::component
    end
  end

  subgraph fd["github.com/remisb/foundation"]
    direction TB
    subgraph fdl["launcher"]
      direction LR
      fl["launcher<br/>registry: tiles, audiences, pins,<br/>feedback, versions, channels;<br/>Publish, Prune"]:::external
      flpg["launcherpg<br/>the Repository, its SQL"]:::external
      flhttp["launcherhttp<br/>the registry's routes;<br/>AppsOrigin: pages and files"]:::external
    end
    subgraph fdgo["Go packages PPE uses"]
      direction LR
      fid["identity · identitypg<br/>sign-in, sessions, security log,<br/>second factor, app tokens"]:::external
      facc["access · accesspg<br/>roles and grants"]:::external
      fkeys["keys<br/>key rings"]:::external
      flinks["links · linkspg<br/>NewToken, HashToken;<br/>one-time codes"]:::external
      ffiles["files<br/>the published builds' store"]:::external
      fhttpx["httpx<br/>routes by policy, problem+json"]:::external
      kit["kit<br/>Principal, Action, Authorizer,<br/>Auditor, AppSpec, Encode, Hash"]:::external
      kapperr["kit/apperr<br/>the one error type"]:::external
      retention["retention<br/>documents' due dates"]:::external
      fjobs["jobs<br/>named tasks under an advisory lock"]:::external
    end
    subgraph fdweb["npm packages"]
      direction LR
      fcore["@remisb/foundation-core<br/>wire types, tile and channel rules,<br/>createAppClient, words"]:::external
      freact["@remisb/foundation-react<br/>LauncherScreen, ChannelStripe"]:::external
    end
  end

  pg[("Postgres<br/>schemas launcher, identity,<br/>access, links")]:::container

  main -->|"launcherpg.New"| flpg
  main -->|"identitypg.New"| fid
  main -->|"linkspg.New"| flinks
  main -->|"files.Open"| ffiles
  ports -->|"given to NewService"| fl
  ports -->|"Register"| flhttp
  ports -->|"launcherApps, given to"| fid
  ports --> fhttpx
  appsgo -->|"AppsOrigin, Policy"| flhttp
  appsgo -->|"Publish, Prune"| fl
  appsgo -->|"app tokens"| fid
  signin --> fid
  signin --> facc
  signin --> fkeys
  signin --> flinks
  roles --> facc
  flhttp --> fl
  flhttp --> fhttpx
  flpg --> fl
  fl --> ffiles
  flpg -->|"schema launcher"| pg
  fid -->|"schema identity"| pg
  facc -->|"schema access"| pg
  flinks -->|"schema links"| pg
  mig -->|"same SQL as launcherpg's,<br/>tested"| flpg
  mig --> pg
  launcherapp --> ppelauncher
  launcherapp --> fcore
  launcherapp --> freact
  ppelauncher --> fcore
  ppelauncher --> freact
  appshell -->|"createAppClient"| fcore
  freact --> fcore
  caddyfile -->|"the apps origin, whole"| appsgo
  authz --> kit
  authz --> kapperr
  tokens --> flinks
  hashers --> kit
  askers --> kit
  askers -->|"asks, in the API"| facc
  askers -->|"asks, by default"| authz
  retainers --> retention
  jobsgo --> fjobs
  errs --> kapperr

  classDef component fill:#85bbf0,stroke:#5d82a8,color:#0b2136
  classDef container fill:#438dd5,stroke:#2e6295,color:#ffffff
  classDef external fill:#8b8b8b,stroke:#6b6b6b,color:#ffffff
```

## Tables: every edge

The diagrams group the edges; these tables list them all, so a diagram can be checked against
them. They are `go list` and the `package.json` files on 2026-12-09.

### Go packages

Each package's imports from this repository and from remisb modules (`internal/` and the module
path `github.com/remisb/` left out), this repository's first. Tests, `internal/db/dbtest`,
`internal/db/testlock` (and `cmd/testlock`, which imports only it) and the test helpers
`domain/role/roletest` and `vault/docx/docxtest` are left out.

| Package | Imports |
| --- | --- |
| `cmd/api` | every package below but `email`, `pdffonts`, `placeholder`, `platform/sealedtable`; `foundation/access`, `foundation/files`, `foundation/httpx`, `foundation/identity`, `foundation/identity/identitypg`, `foundation/jobs`, `foundation/kit`, `foundation/kit/apperr`, `foundation/launcher`, `foundation/launcher/launcherhttp`, `foundation/launcher/launcherpg`, `foundation/links`, `foundation/links/linkspg`, `muxstack/middleware` |
| `aiusage` | `audit`, `sealbox`, `foundation/kit/apperr` |
| `audit` | `foundation/kit`, `foundation/kit/apperr` |
| `docpdf` | `pdffonts`, `vault/template`, `pdf-mini`, `pdf-mini/layout` |
| `domain/asset` | `audit`, `files`, `platform/authz`, `sealbox`, `foundation/kit`, `foundation/kit/apperr` |
| `domain/backup` | `dbbackup`, `dbbackup/postgres` |
| `domain/catalogue` | `audit`, `domain/size`, `platform/authz`, `foundation/kit`, `foundation/kit/apperr` |
| `domain/company` | `audit`, `foundation/kit/apperr` |
| `domain/dashboard` | `domain/catalogue`, `domain/order`, `domain/size`, `foundation/kit/apperr` |
| `domain/employee` | `audit`, `domain/size`, `personnel/mrz`, `platform/authz`, `foundation/kit`, `foundation/kit/apperr` |
| `domain/employeephoto` | `audit`, `files`, `foundation/kit/apperr` |
| `domain/itemset` | `audit`, `foundation/kit/apperr` |
| `domain/mailtemplate` | `audit`, `placeholder`, `foundation/kit/apperr` |
| `domain/order` | `audit`, `domain/size`, `foundation/kit`, `foundation/kit/apperr`, `foundation/links` |
| `domain/role` | `audit`, `foundation/access`, `foundation/access/accesspg`, `foundation/identity`, `foundation/kit`, `foundation/kit/apperr` |
| `domain/settings` | `audit`, `email`, `foundation/kit/apperr` |
| `domain/share` | `audit`, `foundation/kit/apperr`, `foundation/links` |
| `domain/supplier` | `audit`, `email`, `foundation/kit/apperr` |
| `domain/user` | `audit`, `domain/role`, `email`, `foundation/identity`, `foundation/kit`, `foundation/kit/apperr` |
| `formpdf` | `domain/asset`, `pdffonts`, `pdf-mini`, `pdf-mini/layout` |
| `outbox` | `platform/errtext` |
| `pdffonts` | `pdf-mini` |
| `personnel/colour` | `aiusage`, `foundation/kit/apperr` |
| `personnel/document` | `audit`, `personnel/mrz`, `platform/sealedtable`, `sealbox`, `foundation/kit/apperr`, `foundation/retention` |
| `personnel/scan` | `audit`, `personnel/document`, `personnel/mrz`, `platform/sealedtable`, `sealbox`, `foundation/kit/apperr` |
| `platform/authz` | `foundation/kit`, `foundation/kit/apperr` |
| `platform/errtext` | `foundation/kit/apperr` |
| `platform/identitykeys` | `sealbox`, `foundation/keys` |
| `platform/ppeidentity` | `audit`, `platform/identitykeys`, `foundation/access`, `foundation/identity`, `foundation/kit`, `foundation/links` |
| `platform/sealedtable` | `sealbox` |
| `recordpdf` | `domain/order`, `formpdf`, `pdf-mini`, `pdf-mini/layout` |
| `registerpdf` | `domain/asset`, `formpdf`, `pdf-mini`, `pdf-mini/layout` |
| `security` | `audit`, `foundation/kit/apperr` |
| `system` | `audit`, `foundation/kit/apperr` |
| `usage` | `audit` |
| `vault` | `files` |
| `vault/document` | `audit`, `docpdf`, `files`, `outbox`, `platform/authz`, `platform/sealedtable`, `sealbox`, `vault`, `vault/docx`, `vault/extract`, `vault/template`, `foundation/kit`, `foundation/kit/apperr`, `foundation/retention` |
| `vault/docx` | `placeholder` |
| `vault/extract` | `files` |
| `vault/template` | `audit`, `files`, `vault`, `vault/docx`, `foundation/kit`, `foundation/kit/apperr` |
| `db`, `domain/size`, `email`, `files`, `monitor`, `overview`, `personnel/mrz`, `placeholder`, `sealbox`, `tsa` | none |

### Web packages

Each app's and package's `@ppe/*` and `@remisb/*` dependencies, and its main outside ones.

| App or package | Uses |
| --- | --- |
| `apps/workwear` | `api-client`, `app-shell`, `audit`, `backups`, `i18n`, `launcher`, `routing`, `ui`; `@base-ui/react` |
| `apps/admin` | `api-client`, `app-shell`, `audit`, `backups`, `i18n`, `launcher`, `routing`, `ui` |
| `apps/launcher` | `api-client`, `app-shell`, `i18n`, `launcher`, `routing`, `ui`, `@remisb/foundation-core`, `@remisb/foundation-react` |
| `apps/sim-scan` | `api-client`, `app-shell`, `i18n`, `launcher`, `routing`, `scan-kit`, `sim-scan`, `ui` |
| `apps/docs-import` | `api-client`, `app-shell`, `i18n`, `id-docs`, `launcher`, `mrz`, `routing`, `scan-kit`, `ui` |
| `apps/docs-scan` | `api-client`, `app-shell`, `i18n`, `id-docs`, `launcher`, `mrz`, `routing`, `scan-kit`, `ui`; `@tesseract.js-data/lit` |
| `packages/app-shell` | `api-client`, `i18n`, `routing`, `ui`, `@remisb/foundation-core` |
| `packages/launcher` | `api-client`, `app-shell`, `i18n`, `routing`, `ui`, `@remisb/foundation-core`, `@remisb/foundation-react` |
| `packages/ui` | `api-client`, `i18n`; `@ui-sdk/core`, `@ui-sdk/react`, `@base-ui/react`, Tailwind, shadcn |
| `packages/audit` | `api-client`, `i18n`, `ui` |
| `packages/backups` | `api-client`, `i18n`, `ui` |
| `packages/id-docs` | `api-client`, `mrz`, `routing`, `scan-kit`, `ui` |
| `packages/sim-scan` | `api-client`, `i18n`, `scan-kit`, `ui`; `@tesseract.js-data/eng` |
| `packages/mrz` | `scan-kit` |
| `packages/scan-kit` | `ui`; `tesseract.js`, `zxing-wasm` |
| `packages/api-client`, `packages/i18n`, `packages/routing` | none |

### Containers

From `docker-compose.prod.yml` and `deploy/Caddyfile`.

| Service | Image | Does |
| --- | --- | --- |
| `caddy` | `ppe-next2-web` (Caddy with the built apps) | TLS for two sites. The staff origin (`SITE_HOST`) serves `/`, `/admin/` and `/apps/` (App Launcher) and proxies `/api/`, `/health`, `/ready` and every other `/apps/` address to `api`; the apps origin (`API_APPS_URL`) is proxied to `api` whole. Imports `deploy/sites/*.caddy` (data-sync-ui on its own name) |
| `api` | `ppe-next2-api` | The API, the apps origin's pages and files (from the files store), and the hourly upkeep (by default); its subcommands are the command line |
| `docworker` | `ppe-next2-docworker` (root `Dockerfile`, target `docworker`) | `api -worker`: the outbox's jobs, with Poppler, Tesseract and LibreOffice |
| `backup` | `ppe-next2-backup` (`deploy/backup.Dockerfile`) | dbbackup's agent on the Postgres image |
| `migrate` | Postgres image | One-shot: `deploy/migrate.sh` applies `internal/db/migrations` |
| `db` | `postgres:18-alpine` | The one database |
| volumes | `db-data`, `backups`, `caddy-data`, `caddy-config` | |
