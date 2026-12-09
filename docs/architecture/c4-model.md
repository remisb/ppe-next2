# C4 model

The whole of PPE-next2 in the [C4 model](https://c4model.com)'s levels, from the system in its
surroundings down to the Go packages, the web packages and the two remisb modules it is built on:
App Launcher (`github.com/remisb/applauncher`) and the foundation (`github.com/remisb/foundation`).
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
| Dashed | Planned, not built |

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
  github -.->|"applauncher, foundation, dbbackup,<br/>pdf-mini, muxstack at build"| ppe

  classDef person fill:#08427b,stroke:#052e56,color:#ffffff
  classDef system fill:#1168bd,stroke:#0b4884,color:#ffffff
  classDef external fill:#8b8b8b,stroke:#6b6b6b,color:#ffffff
```

## Level 2: Containers

What runs on the droplet (`docker-compose.prod.yml`) and in the browser. Every app is on one
origin, so one sign-in (the session cookie) serves them all. The `api` image is also the
command line: `-worker`, `-publish-app`, `-prune-apps`, `-import-sims`, `-vault-backfill`,
`-vault-reindex`, `-rewrap`, `-reseal-sim-codes`, `-seed-admin`, `-seed-demo`, `-healthcheck`.

```mermaid
flowchart TB
  people["Staff, employees, testers,<br/>link holders<br/>[Person]"]:::person

  subgraph browser["The user's browser"]
    workwear["Staff app: workwear<br/>[React SPA, at /]<br/>Orders, Employees, Catalogue,<br/>Company Assets, Document Vault"]:::container
    adminapp["Administration: admin<br/>[React SPA, at /admin/]<br/>Users, roles, audit, security,<br/>system, settings, Manage apps"]:::container
    launcherapp["App Launcher: launcher<br/>[React SPA, at /apps/]<br/>Tiles, pins, versions"]:::container
    published["Published apps<br/>[React SPAs, versioned, at /apps/slug/]<br/>sim-scan, docs-import, docs-scan"]:::container
  end

  subgraph droplet["DigitalOcean droplet: docker compose"]
    caddy["caddy<br/>[Container: Caddy, web image]<br/>TLS on one origin; serves the SPAs<br/>and published files; proxies the API"]:::container
    api["api<br/>[Container: Go, cmd/api]<br/>REST /api/v1, sign-in, permissions,<br/>domains, hourly upkeep; the CLI"]:::container
    worker["docworker<br/>[Container: Go, api -worker]<br/>Outbox jobs: text and OCR,<br/>archive PDFs, DOCX to PDF"]:::container
    backup["backup<br/>[Container: dbbackup agent]<br/>Scheduled pg_dump"]:::container
    migrate["migrate<br/>[Container: one-shot, psql]<br/>Applies internal/db/migrations"]:::container
    db[("db<br/>[Container: Postgres 18]<br/>Schemas public, vault, personnel,<br/>launcher, outbox")]:::container
    vpub[("published<br/>[Volume]<br/>profile/slug/version builds")]:::store
    vbak[("backups<br/>[Volume]<br/>Dumps")]:::store
  end

  spaces["DigitalOcean Spaces<br/>[External system]"]:::external
  tsa["DigiCert TSA<br/>[External system]"]:::external
  openai["OpenAI API<br/>[External system]"]:::external
  insights["DigitalOcean Insights<br/>[External system]"]:::external

  people -->|"HTTPS"| caddy
  caddy -->|"serves the builds"| browser
  browser -->|"JSON /api/v1, session cookie,<br/>X-PPE-App, via caddy"| api
  caddy -->|"reverse proxy /api/,<br/>/apps/slug/ pages"| api
  caddy -->|"reads files"| vpub
  api -->|"publish-app"| vpub
  api -->|"pgx, role ppe_app"| db
  worker -->|"claims outbox.jobs, pgx"| db
  backup -->|"pg_dump, dbbackup_runs"| db
  backup -->|"writes"| vbak
  migrate -->|"owner role"| db
  api -->|"files, S3"| spaces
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
tables.

```mermaid
flowchart TB
  subgraph http["cmd/api: HTTP, wiring and the command line"]
    direction LR
    router["Router and sign-in<br/>[Go: router.go, http.go, authn.go, auth-cookie.go, authz.go]<br/>Routes, each with its permission; session cookie or access token"]:::component
    routes["Route handlers<br/>[Go: *-routes.go]<br/>JSON per domain; the only code that speaks HTTP"]:::component
    adapters["Adapters<br/>[Go: checkers.go, wire_vault.go]<br/>Fill the domains' ports with other domains' services"]:::component
    launcherwire["App Launcher's host<br/>[Go: launcher-routes.go, launcher-tiles.go, published-app-routes.go]"]:::component
    jobsgo["Background<br/>[Go: jobs.go, worker.go]<br/>Upkeep tasks, outbox handlers"]:::component
    cli["Server and subcommands<br/>[Go: main.go, config.go, import-sims.go,<br/>publish-app.go, vault-backfill.go, seed-demo.go]"]:::component
  end

  iam["Users and sign-in<br/>[Go packages]<br/>domain/user · domain/session · domain/role<br/>security · platform/authz"]:::component
  ww["Workwear and people<br/>[Go packages]<br/>domain/employee · employeephoto · company<br/>catalogue · supplier · itemset · size · order<br/>dashboard · share · settings · mailtemplate"]:::component
  assets["Company Assets<br/>[Go package]<br/>domain/asset: SIM cards, equipment"]:::component
  vault["Document Vault<br/>[Go packages]<br/>vault · vault/document · vault/template<br/>vault/docx · vault/extract"]:::component
  personnel["Personnel files, sensitive<br/>[Go packages]<br/>personnel/document · personnel/scan<br/>personnel/mrz · personnel/colour · aiusage"]:::component
  print["Printed documents<br/>[Go packages]<br/>docpdf · formpdf · recordpdf<br/>registerpdf · pdffonts"]:::component
  ops["Administration and operations<br/>[Go packages]<br/>audit · tsa · system · monitor<br/>overview · usage · domain/backup"]:::component
  platform["Platform, knows no domain<br/>[Go packages]<br/>outbox · files · sealbox · platform/sealedtable<br/>placeholder · email · apperr · db"]:::component

  applauncher["applauncher<br/>[remisb module]<br/>launcher · launcherhttp · releases"]:::external
  foundation["foundation<br/>[remisb module]<br/>kit · kit/apperr · links · retention · jobs"]:::external
  libs["Libraries<br/>[remisb modules]<br/>muxstack/middleware · pdf-mini · dbbackup"]:::external
  pg[("Postgres<br/>[Container]")]:::container

  http -->|"calls services"| iam
  http -->|"calls services"| ww
  http -->|"calls services"| assets
  http -->|"calls services"| vault
  http -->|"calls services"| personnel
  http -->|"calls services"| ops
  http -->|"draws PDFs"| print
  http -->|"mounts registry and pages"| applauncher
  http -->|"upkeep runner, kit"| foundation
  http -->|"middleware"| libs
  ww -->|"field masks, prices"| iam
  ww -->|"employee reads MRZ names"| personnel
  assets -->|"kinds' access"| iam
  vault -->|"labels' access"| iam
  vault -->|"docpdf draws templates"| print
  print -->|"form, register"| assets
  print -->|"Items Given Record"| ww
  iam -->|"records changes"| ops
  ww -->|"records changes"| ops
  assets -->|"records changes"| ops
  vault -->|"records changes"| ops
  personnel -->|"records changes"| ops
  vault -->|"outbox, files, sealing"| platform
  personnel -->|"sealing"| platform
  assets -->|"files, sealing"| platform
  ww -->|"files, placeholders, errors"| platform
  ops -->|"errors"| platform
  iam -->|"kit.Authorizer"| foundation
  ww -->|"links, kit.Hash"| foundation
  vault -->|"retention, kit.Hash"| foundation
  personnel -->|"retention"| foundation
  print -->|"pdf-mini"| libs
  ops -->|"dbbackup's runs"| libs
  http -->|"pgx, role ppe_app"| pg
  applauncher -->|"schema launcher"| pg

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
    t1["security events purge<br/>error list purge<br/>usage activity purge<br/>database size sample<br/>data quality sample"]:::component
    t2["audit sealing<br/>audit timestamping<br/>audit verification<br/>audit purge"]:::component
    t3["personnel files shredding<br/>kept scans purge<br/>shared links erasing<br/>document shredding<br/>render purge"]:::component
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
it reaches the API through `@ppe/api-client`. A new published app starts from
`web/templates/published-app` (`make new-app`).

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
    appshell["@ppe/app-shell<br/>sign-in, session, frame"]:::component
    launcherpkg["@ppe/launcher<br/>Apps entry, SignedIn, AppFrame,<br/>ChannelStripe, published apps"]:::component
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
    lcore["@remisb/launcher-core<br/>[applauncher npm]"]:::external
    lreact["@remisb/launcher-react<br/>[applauncher npm]"]:::external
    uisdk["@ui-sdk/core, @ui-sdk/react,<br/>@base-ui/react, Tailwind"]:::external
    ocr["tesseract.js, zxing-wasm"]:::external
  end

  api["API<br/>[Container: Go]<br/>/api/v1 via caddy"]:::container

  apps -->|"every app"| shared
  workwear --> audit
  workwear --> backups
  adminapp --> audit
  adminapp --> backups
  launcherapp --> lcore
  launcherapp --> lreact
  simscan --> simscanpkg
  simscan --> scankit
  docsimport --> iddocs
  docsimport --> mrz
  docsimport --> scankit
  docsscan --> iddocs
  docsscan --> mrz
  docsscan --> scankit
  launcherpkg --> appshell
  launcherpkg --> lcore
  launcherpkg --> lreact
  appshell --> ui
  appshell --> routing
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

Where PPE-next2 ends and the two remisb modules begin. Both are private repositories required at
a tag; App Launcher also ships two npm packages installed from it at a tag. The module never signs
anyone in, decides access or reads the host's tables: PPE gives it what it needs through the
ports in the middle ([ADR 0009](adr/0009-app-launcher-as-a-reusable-module.md)). PPE uses five of
the foundation's packages today; `identity`, `access`, the `Auditor` and its `launcher` come with
A11 and P7 (`remisb/foundation` `docs/review/11-ppe-migration.md`). App Launcher does not depend
on the foundation.

```mermaid
flowchart TB
  subgraph ppe["PPE-next2: this repository"]
    direction TB
    subgraph ppego["Go"]
      direction LR
      main["cmd/api main.go<br/>wiring"]:::component
      ports["Ports PPE implements<br/>launcherhttp.Host: Actor, Can, Decode, Write, Error<br/>launcher.Config: launcherConfig, launcher-tiles.go<br/>launcher.UserNames, launcherAudit, TrialStats<br/>releases.Config: releasesConfig"]:::component
      jobsgo["cmd/api jobs.go<br/>upkeep tasks"]:::component
      authz["platform/authz<br/>kit.Authorizer, kit.Principal"]:::component
      users["order, share<br/>confirmation and Share Link tokens"]:::component
      hashers["order, asset, vault/template,<br/>vault/document<br/>kit.Hash, kit.Encode"]:::component
      askers["asset, catalogue, employee,<br/>vault/document<br/>kit.Principal to the Authorizer"]:::component
      retainers["vault/document, personnel/document<br/>when a document is due"]:::component
      mig["internal/db migrations<br/>0042, 0068: schema launcher"]:::component
    end
    subgraph ppeweb["Web and deploy"]
      direction LR
      ppelauncher["@ppe/launcher<br/>binds the launcher to this site"]:::component
      launcherapp["web/apps/launcher"]:::component
      caddyfile["deploy/Caddyfile<br/>import launcher"]:::component
      snippet["deploy/caddy/launcher.caddy<br/>the module's snippet, same text"]:::component
    end
  end

  subgraph al["github.com/remisb/applauncher"]
    direction TB
    subgraph algo["Go packages"]
      direction LR
      almig["applauncher<br/>Migrations, SQL"]:::external
      allauncher["launcher<br/>registry: tiles, audiences, pins,<br/>feedback, versions, channels;<br/>Service, PostgresRepository"]:::external
      alhttp["launcherhttp<br/>the registry's routes"]:::external
      alrel["releases<br/>Pages at /apps/slug/,<br/>publish and prune builds"]:::external
    end
    subgraph alweb["npm packages and Caddy"]
      direction LR
      alcore["@remisb/launcher-core<br/>wire types, tile and channel rules,<br/>recent apps, words"]:::external
      alreact["@remisb/launcher-react<br/>LauncherScreen, ChannelStripe,<br/>TileIcon, useLauncherList"]:::external
      alcaddy["caddy/launcher.caddy"]:::external
    end
  end

  subgraph fd["github.com/remisb/foundation"]
    direction LR
    kit["kit<br/>Principal, Action, Authorizer,<br/>Encode, Hash"]:::external
    kapperr["kit/apperr<br/>the one error type"]:::external
    links["links<br/>NewToken, HashToken"]:::external
    retention["retention<br/>documents' due dates"]:::external
    fjobs["jobs<br/>named tasks under an advisory lock"]:::external
    planned["identity, access, Auditor, launcher<br/>[planned: A11, P7]"]:::planned
  end

  pg[("Postgres<br/>schema launcher")]:::container

  main -->|"NewService, NewPostgresRepository"| allauncher
  main -->|"mounts Routes"| alhttp
  main -->|"NewPages, publish, prune"| alrel
  ports -->|"given to"| allauncher
  ports -->|"given to"| alhttp
  ports -->|"given to"| alrel
  alhttp --> allauncher
  alrel --> allauncher
  allauncher --> pg
  mig -->|"same schema as<br/>applauncher.Migrations, tested"| almig
  mig --> pg
  launcherapp --> ppelauncher
  launcherapp --> alcore
  launcherapp --> alreact
  ppelauncher --> alcore
  ppelauncher --> alreact
  alreact --> alcore
  caddyfile --> snippet
  snippet -.->|"copied from"| alcaddy
  authz --> kit
  authz --> kapperr
  users --> links
  hashers --> kit
  askers --> kit
  askers -->|"asks"| authz
  retainers --> retention
  jobsgo --> fjobs
  authz -.->|"replaced at A11"| planned
  allauncher -.->|"foundation's launcher, P7"| planned

  classDef component fill:#85bbf0,stroke:#5d82a8,color:#0b2136
  classDef container fill:#438dd5,stroke:#2e6295,color:#ffffff
  classDef external fill:#8b8b8b,stroke:#6b6b6b,color:#ffffff
  classDef planned fill:#ffffff,stroke:#8b8b8b,color:#5b5e74,stroke-dasharray:5 4
```

## Tables: every edge

The diagrams group the edges; these tables list them all, so a diagram can be checked against
them. They are `go list` and the `package.json` files on 2026-12-09.

### Go packages

Each package's imports from this repository and from remisb modules (`internal/` and the module
path `github.com/remisb/` left out). Tests, `internal/db/dbtest` and `internal/db/testlock` are
left out.

| Package | Imports |
| --- | --- |
| `cmd/api` | every package below but `email`, `placeholder`, `pdffonts`, `platform/sealedtable`; `applauncher/launcher`, `applauncher/launcherhttp`, `applauncher/releases`, `foundation/jobs`, `foundation/kit`, `muxstack/middleware` |
| `aiusage` | `apperr`, `audit`, `sealbox` |
| `audit` | `apperr` |
| `docpdf` | `pdffonts`, `vault/template`, `pdf-mini`, `pdf-mini/layout` |
| `domain/asset` | `apperr`, `audit`, `files`, `platform/authz`, `sealbox`, `foundation/kit` |
| `domain/backup` | `dbbackup`, `dbbackup/postgres` |
| `domain/catalogue` | `apperr`, `audit`, `domain/size`, `platform/authz`, `foundation/kit` |
| `domain/company` | `apperr`, `audit` |
| `domain/dashboard` | `apperr`, `domain/catalogue`, `domain/order`, `domain/size` |
| `domain/employee` | `apperr`, `audit`, `domain/size`, `personnel/mrz`, `platform/authz`, `foundation/kit` |
| `domain/employeephoto` | `apperr`, `audit`, `files` |
| `domain/itemset` | `apperr`, `audit` |
| `domain/mailtemplate` | `apperr`, `audit`, `placeholder` |
| `domain/order` | `apperr`, `audit`, `domain/size`, `foundation/kit`, `foundation/links` |
| `domain/role` | `apperr`, `audit` |
| `domain/session` | `apperr`, `security` |
| `domain/settings` | `apperr`, `audit`, `email` |
| `domain/share` | `apperr`, `audit`, `foundation/links` |
| `domain/supplier` | `apperr`, `audit`, `email` |
| `domain/user` | `apperr`, `audit`, `domain/role`, `email` |
| `formpdf` | `domain/asset`, `pdffonts`, `pdf-mini`, `pdf-mini/layout` |
| `pdffonts` | `pdf-mini` |
| `personnel/colour` | `aiusage`, `apperr` |
| `personnel/document` | `apperr`, `audit`, `personnel/mrz`, `platform/sealedtable`, `sealbox`, `foundation/retention` |
| `personnel/scan` | `apperr`, `audit`, `personnel/document`, `personnel/mrz`, `platform/sealedtable`, `sealbox` |
| `platform/authz` | `foundation/kit`, `foundation/kit/apperr` |
| `platform/sealedtable` | `sealbox` |
| `recordpdf` | `domain/order`, `formpdf`, `pdf-mini`, `pdf-mini/layout` |
| `registerpdf` | `domain/asset`, `formpdf`, `pdf-mini`, `pdf-mini/layout` |
| `security` | `apperr`, `audit` |
| `system` | `apperr`, `audit` |
| `usage` | `audit` |
| `vault` | `files` |
| `vault/docx` | `placeholder` |
| `vault/extract` | `files` |
| `vault/template` | `apperr`, `audit`, `files`, `vault`, `vault/docx`, `foundation/kit` |
| `vault/document` | `apperr`, `audit`, `docpdf`, `files`, `outbox`, `platform/authz`, `platform/sealedtable`, `sealbox`, `vault`, `vault/docx`, `vault/extract`, `vault/template`, `foundation/kit`, `foundation/retention` |
| `apperr`, `db`, `domain/size`, `email`, `files`, `monitor`, `outbox`, `overview`, `personnel/mrz`, `placeholder`, `sealbox`, `tsa` | none |

### Web packages

Each app's and package's `@ppe/*` and `@remisb/*` dependencies, and its main outside ones.

| App or package | Uses |
| --- | --- |
| `apps/workwear` | `api-client`, `app-shell`, `audit`, `backups`, `i18n`, `launcher`, `routing`, `ui`; `@base-ui/react` |
| `apps/admin` | `api-client`, `app-shell`, `audit`, `backups`, `i18n`, `launcher`, `routing`, `ui` |
| `apps/launcher` | `api-client`, `app-shell`, `i18n`, `launcher`, `routing`, `ui`, `@remisb/launcher-core`, `@remisb/launcher-react` |
| `apps/sim-scan` | `api-client`, `app-shell`, `i18n`, `launcher`, `routing`, `scan-kit`, `sim-scan`, `ui` |
| `apps/docs-import` | `api-client`, `app-shell`, `i18n`, `id-docs`, `launcher`, `mrz`, `routing`, `scan-kit`, `ui` |
| `apps/docs-scan` | `api-client`, `app-shell`, `i18n`, `id-docs`, `launcher`, `mrz`, `routing`, `scan-kit`, `ui`; `@tesseract.js-data/lit` |
| `packages/app-shell` | `api-client`, `i18n`, `routing`, `ui` |
| `packages/launcher` | `api-client`, `app-shell`, `i18n`, `routing`, `ui`, `@remisb/launcher-core`, `@remisb/launcher-react` |
| `packages/ui` | `api-client`, `i18n`; `@ui-sdk/core`, `@ui-sdk/react`, `@base-ui/react`, Tailwind, shadcn |
| `packages/audit` | `api-client`, `i18n`, `ui` |
| `packages/backups` | `api-client`, `i18n`, `ui` |
| `packages/id-docs` | `api-client`, `mrz`, `routing`, `scan-kit`, `ui` |
| `packages/sim-scan` | `api-client`, `i18n`, `scan-kit`, `ui`; `@tesseract.js-data/eng` |
| `packages/mrz` | `scan-kit` |
| `packages/scan-kit` | `ui`; `tesseract.js`, `zxing-wasm` |
| `packages/api-client`, `packages/i18n`, `packages/routing` | none |

### Containers

From `docker-compose.prod.yml`.

| Service | Image | Does |
| --- | --- | --- |
| `caddy` | `ppe-next2-web` (Caddy with the built apps) | TLS, serves `/`, `/admin/`, `/apps/` and the `published` volume, proxies `/api/` and published apps' pages to `api`; imports `deploy/sites/*.caddy` (data-sync-ui on its own name) |
| `api` | `ppe-next2-api` | The API and the hourly upkeep (by default); its subcommands are the command line |
| `docworker` | `ppe-next2-docworker` (root `Dockerfile`, target `docworker`) | `api -worker`: the outbox's jobs, with Poppler, Tesseract and LibreOffice |
| `backup` | `ppe-next2-backup` (`deploy/backup.Dockerfile`) | dbbackup's agent on the Postgres image |
| `migrate` | Postgres image | One-shot: `deploy/migrate.sh` applies `internal/db/migrations` |
| `db` | `postgres:18-alpine` | The one database |
| volumes | `db-data`, `backups`, `published`, `caddy-data`, `caddy-config` | |
