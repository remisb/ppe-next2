# Backups

The database holds everything that cannot be recreated: orders, confirmation evidence,
the audit trail. The `backup` service in `docker-compose.prod.yml` backs it up. It is the
agent from [github.com/remisb/dbbackup](https://github.com/remisb/dbbackup), built on the
same Postgres image as the database. It runs `pg_dump` on a schedule, stores the file,
deletes old ones and records every run in the database. Administrators see the result on
the **Backups** screen. What the screen shows: [specs/backup-service.md](specs/backup-service.md).

## Configuration (`.env.prod`)

| Variable | Default | |
| --- | --- | --- |
| `DBBACKUP_SCHEDULE` | `0 3 * * *` | cron, read in `API_ORG_TIMEZONE` |
| `DBBACKUP_TARGET` | `file:///backups` | the `backups` volume on this server; or `s3://bucket/prefix?endpoint=host&region=r` |
| `DBBACKUP_S3_ACCESS_KEY`, `DBBACKUP_S3_SECRET_KEY` | | for an `s3://` target |
| `DBBACKUP_KEEP_DAYS` / `DBBACKUP_KEEP_LAST` | `14` / `7` | delete backups older than the days, but always keep the newest N |
| `DBBACKUP_ENCRYPT` | (off) | `age:<public key>`: encrypt before storing |
| `DBBACKUP_VERSION` | `v0.1.0` | the dbbackup version `deploy/backup.Dockerfile` installs |
| `POSTGRES_IMAGE` | `postgres:18-alpine` | shared by `db`, `migrate` and `backup` |

After a change: `make prod-build && make prod-up`.

### The GitHub token (dbbackup, pdf-mini, applauncher and foundation are private repositories)

The `api` image (Go module download) fetches `github.com/remisb/dbbackup`,
`github.com/remisb/pdf-mini` (the assignment form's PDF), `github.com/remisb/applauncher`
(App Launcher, ADR 0009) and `github.com/remisb/foundation` (the platform packages,
`docs/project-map.md`) from GitHub, and the `backup`
image (`go install`) fetches dbbackup. They read a token from the file `.github-token`
next to `.env.prod`, passed to the build as a BuildKit secret, so it never ends up in an
image or a layer:

1. On GitHub: Settings → Developer settings → Fine-grained tokens → Generate. Resource
   owner remisb, repository access "Only select repositories": `remisb/dbbackup`,
   `remisb/pdf-mini`, `remisb/applauncher` and `remisb/foundation`, permissions Contents: Read-only. (An existing
   token: edit it and add the missing repositories; the file and the CI secret need not change.) Give it a long expiry and note the date.
2. On the droplet: `install -m 600 /dev/stdin /opt/ppe-next2/.github-token`, paste the
   token, then Ctrl-D.
3. CI: add the same kind of token as the repository secret `DBBACKUP_READ_TOKEN` of
   remisb/ppe-next2.

When the token expires, builds fail at `go mod download` / `go install` with an
authentication error: replace the file (and the CI secret). The running containers are
unaffected. A development machine needs the file only for `make backup-once`. Go itself
uses your own git credentials: `GOPRIVATE=github.com/remisb/*`.

### Off the server: DigitalOcean Spaces

A backup on the droplet is lost with the droplet. Keep them in Spaces, in another region
than the droplet (the droplet is in ams3, so use fra1, for example):

1. In the DigitalOcean control panel, create a Spaces bucket (private, file listing off) in fra1,
   e.g. `ppe-next2-backups`. Spaces costs $5 a month, with 250 GiB included.
2. Under API → Spaces Keys, create a key limited to that bucket (read/write).
3. In `.env.prod`:
   ```
   DBBACKUP_TARGET=s3://ppe-next2-backups/prod?endpoint=fra1.digitaloceanspaces.com&region=fra1
   DBBACKUP_S3_ACCESS_KEY=...
   DBBACKUP_S3_SECRET_KEY=...
   ```
4. `make prod-build && make prod-up && make prod-backup`, then check Administration → System → Backups.

### Uploaded files: signed copies

Company Assets keeps the signed copies of assignment forms (scans and photos) in a Spaces
bucket of their own, not in the database, so **the database backups do not contain them**.
Spaces keeps them durably; versioning keeps every version of every object, so a file
overwritten or deleted by mistake can be brought back. The same Spaces subscription covers
this bucket.

1. In the DigitalOcean control panel, create a second private bucket (file listing off) in fra1,
   e.g. `ppe-next2-files`.
2. Turn versioning on. Spaces offers it through its S3 API, for example with the AWS CLI and
   a Spaces key:
   ```
   aws s3api put-bucket-versioning --bucket ppe-next2-files \
     --versioning-configuration Status=Enabled --endpoint-url https://fra1.digitaloceanspaces.com
   ```
3. Under API → Spaces Keys, create a key limited to that bucket (read/write). Keep it apart
   from the backup key: the API holds this one, the backup agent the other.
4. In `.env.prod`:
   ```
   API_FILES_TARGET=s3://ppe-next2-files/prod?endpoint=fra1.digitaloceanspaces.com&region=fra1
   API_FILES_S3_ACCESS_KEY=...
   API_FILES_S3_SECRET_KEY=...
   ```
5. `make prod-up`; the API's log says `file storage` with the bucket. Until then it logs `no
   file storage` and Upload Signed Form answers that storage is not set up.

A database restore does not touch the bucket. Signed copies uploaded after the backup being
restored stay in the bucket, named by no row; nothing reads them, and they can be left there.
Since the Document Vault's phase 5 (migration 0065) signed copies are vault documents: those
moved keep their `signed-copies/…` keys, newer ones are under `vault/…`, both in this bucket.
After restoring a backup older than 0065, `make prod-up` runs the migration again, and
`make prod-vault-backfill` checks that every copy's file is in the bucket with its hash.
Since phase 6 the vault also keeps a PDF of each stored assignment form and given order's
Items Given Record (`vault/…`). They are copies: the snapshots and hashes they are drawn from
are in the database. After a restore, `make prod-vault-backfill COMMIT=yes` queues any record
the restored database has no copy of, and the worker draws it again.

### The SIM codes key (`API_SIM_CODES_KEY`)

SIM cards' PIN and PUK are sealed by the API under `API_SIM_CODES_KEY` (ADR 0005,
`asset_sim_codes`), which is in `.env.prod` and nowhere in the database: a backup holds only
their ciphertext. So the key must be kept **apart from the backups**, as the age key is: a copy
in a password manager, off the server. A restore on a new server needs the same key in its
`.env.prod`; with another key the API starts, but Show PIN and PUK fails for every card. Lost,
the codes are gone (the cards' carriers still have them; Add PIN and PUK keeps them again).
Generate it once with `openssl rand -hex 32` and never reuse `API_AUTH_KEY` (or `API_JWT_SECRET`).

#### Changing a sealing key

The same steps change any of the five sealing keys: SIM codes (`API_SIM_CODES_KEY`, purpose
`sim_codes`), Personnel files (`API_PERSONNEL_KEY`, `personnel`), the Document Vault
(`API_VAULT_KEY`, `vault`), Settings secrets (`API_SECRETS_KEY`, `secrets`) and authenticator
apps (`API_MFA_KEY`, `mfa`). Below they read for the SIM codes key; for another, use its
variables and purpose. Each sealed row names its key (`key_id`; an authenticator's secret has
it in its first two bytes, `identitykeys`), so the key can be changed without losing a value: by policy, or when it may have been seen
by someone who should not have it. A rewrap seals the wrapped values (data keys, codes, the
OpenAI key) again; it does not re-encrypt what data keys seal. If the old key leaked together
with a database dump or backup, the data keys in that copy are as exposed as before: treat it as
a breach (the people concerned, the documents), not only a key change.

1. Generate the new key (`openssl rand -hex 32`) and keep a copy offline, as the first.
2. In `.env.prod`: move the old key to `API_SIM_CODES_PREVIOUS_KEYS=1:<old key>` (its id is
   the one its rows name, 1 unless it was changed before; several are `1:<key>,2:<key>`), put
   the new one in `API_SIM_CODES_KEY` and give it the next id, `API_SIM_CODES_KEY_ID=2`.
3. `make prod-up`. The API now seals under the new key and opens under both.
4. `make prod-rewrap PURPOSE=sim_codes` (`make prod-reseal-sim-codes` is the same). It seals
   every value again under the new key (for SIM codes each card's PIN and PUK; for Personnel
   files, the Vault and secrets the data keys and the OpenAI key, never the files, which their
   data keys seal) and prints the counts per table (`resealed`, `changed_meanwhile`,
   `not_opened` by key id), never a value. It records nothing in the Audit log (the values are
   the same) and keeps who set them and when. Personnel files' and the Vault's keys are
   rewritten by the owner's functions (migration 0069), as `ppe_app` may not change them. It
   fails when some did not open, naming their key ids: give the API those keys and run it again.
   Run again, it changes nothing. For the Vault, wait an hour after step 3 before step 5: a
   preview or DOCX render sealed under the old key in that hour is not rewrapped, and the upkeep
   removes renders after an hour.
5. Keep the old key **offline** as long as a kept backup is older than step 4 (`DBBACKUP_*`
   retention): restoring one needs it, in `API_SIM_CODES_PREVIOUS_KEYS`, and then step 4
   again. It can leave `.env.prod` once step 4 has run (and `make prod-up` again).

### The Document Vault's key (`API_VAULT_KEY`)

Sealed documents (employment contracts and other employment papers, ADR 0008) are each sealed
with a data key of their own, and those keys are sealed under `API_VAULT_KEY`. The database and
its backups hold only ciphertext, and the files in the bucket are sealed too: **a restore needs
the same key**, and losing it loses every sealed document. Generate it once with
`openssl rand -hex 32`, keep a copy offline beside the SIM codes key, and never reuse another key
here (the API refuses to start if it does). Without the key the API still starts; sealed
documents then answer 503. Changing it (`API_VAULT_KEY_ID`, `API_VAULT_PREVIOUS_KEYS`) follows
"Changing a sealing key" above, with `make prod-rewrap PURPOSE=vault`.

A shredded document's key is deleted at once; the backups still hold its sealed rows and key for
as long as they are kept (`DBBACKUP_KEEP_DAYS`, 14 days), and a versioned bucket keeps the sealed
objects, which no key opens once the last such backup has expired.

### The authenticator apps' key (`API_MFA_KEY`)

The secret of each authenticator app set up for a second factor (A12-5b, `identity.totp`, its
confirmed and its pending column) is sealed under `API_MFA_KEY`, bound to its user. **A restore
needs the same key.** Losing it locks out everyone whose roles need a second factor: their codes
no longer check, and the only way back in is `make prod-reset-second-factor EMAIL=…` for each,
after which they set up a new authenticator at their next sign-in (`docs/deployment.md`). Keep a
copy offline beside the other keys; the API refuses to start without it. Changing it
(`API_MFA_KEY_ID`, `API_MFA_PREVIOUS_KEYS`) follows "Changing a sealing key" above, with
`make prod-rewrap PURPOSE=mfa`. The recovery codes are kept as keyed hashes under a key derived
from `API_AUTH_KEY`, not `API_MFA_KEY`: changing the MFA key keeps them, and a new
`API_AUTH_KEY` voids them all (the authenticators still work; a reset gives new ones).

Rolling back past migration 0081 (`make migrate-down` to 0080) deletes every authenticator and
recovery code: after rolling forward again, everyone with a second factor sets one up again.

### Published apps' builds

The `published` volume (App Launcher's published apps, such as Scan SIMs; `API_APPS_DIR`) is
not backed up: every version is a build of a commit, named by it (`YYYY.MM.DD-<commit>`).
After losing the server, `make prod-up` publishes the deployed commit again, and
`make prod-publish APP=<slug> REF=<commit>` any older version a channel pointed at; the
registry rows (versions, channels) are in the database backups. Publishing a version the
restored database already records writes its files again ("published again: its files were
missing"), so do that for every version a channel points at (Manage apps lists them) before
opening the app: until then its page answers 500. `make prod-up` checks this: its prune step
names each channel whose version's files are missing, with the `make prod-publish` command
that puts them back, and fails.

### Encryption (optional)

On your own computer: `age-keygen -o ppe-backup.key` prints `Public key: age1...`. Put
`DBBACKUP_ENCRYPT=age:age1...` in `.env.prod`. Keep `ppe-backup.key` off the server, in a
password manager or on a USB key. It is needed only to restore. Without it the encrypted
backups cannot be read.

## Commands (on the droplet, in `/opt/ppe-next2`)

```bash
make prod-backup                    # back up now
make prod-backups                   # list stored backups, newest first
make prod-restore                   # names the newest backup and stops
make prod-restore CONFIRM=yes       # restores the newest backup
make prod-restore KEY=<key> IDENTITY=/root/ppe-backup.key CONFIRM=yes   # a chosen, encrypted one
make prod-drill IDENTITY=-          # rehearse a restore apart from the deployment (see Restore drill)
make prod-logs                      # the agent logs each run
```

A restore replaces the database's contents in one transaction (a failed restore changes
nothing). Stop the API first (`docker compose ... stop api`, or accept that requests
during the restore may fail). Start it again with **`make prod-up`**, not a bare restart.
The restore leaves out grants (`--no-acl`), and `migrate` puts back what the API's role
`ppe_app` may do (`internal/db/grants.sql`).

The restored Audit log keeps its seals (`audit_seals`). The upkeep verifies them within the
hour, and Audit log → Verify does so at once. Events after the backup are gone, and so are
their seals, so the chain still holds. The backup history is in the
database too, so after a restore it ends at the restored backup.

## Restore drill (monthly)

A backup that was never restored is not known to work. `make prod-drill`
(`deploy/restore-drill.sh`) rehearses a restore on the droplet, next to the deployment but
apart from it. It never touches the deployment's database:

1. It starts a throwaway Postgres (`POSTGRES_IMAGE`) on a Docker network of its own. The
   deployment's database is not on that network.
2. It restores the newest backup into it, or `KEY=` one from `make prod-backups`, decrypting
   with `IDENTITY=`.
3. It runs `migrate.sh`, as a deploy does. No migration should be pending, and `ppe_app` gets
   back the grants that a restore drops.
4. It runs the API's `-verify-audit`, connected as `ppe_app`, which checks the Audit log
   against its seals.
5. It starts the API on the restored copy as `ppe_app`, until `GET /ready` answers.
6. It prints every table's row count beside the deployment's: `public`'s tables by name, and the
   `access` schema's as `access.<table>`, which hold the roles, their permissions and every
   user's roles since A12-2a (`access.roles`, `access.role_actions`, `access.grants`, `access.versions`).
7. It ends with `drill: PASSED` or `drill: FAILED: <why>`, and removes everything it started
   either way.

The age key stays on your computer. `IDENTITY=-` reads it from standard input, so it travels
over ssh into the restore and is never stored on the droplet. Run it from your computer:

```bash
ssh -i ~/.ssh/id_ed25519 -o IdentitiesOnly=yes root@167.71.68.195 'cd /opt/ppe-next2 && make prod-drill IDENTITY=-' < ~/ppe-backup.key
```

Unencrypted backups need no `IDENTITY`.

**Reading the counts.** Changes made since the backup explain a difference, such as new
orders or sign-ins. `dbbackup_runs` is always one row short, because a backup records its own
run only after the dump. Investigate any other gap, or fewer rows restored where nothing was
deleted since the backup.

**If it fails:**
- `the restore did not complete`: a wrong or missing key, or the bucket's keys in `.env.prod`.
- `migrate.sh failed`: the backup's schema is newer than this checkout, so `git pull` first.
- `does not match its seals`: the backup holds an Audit log that was changed after sealing.
  Treat it as in [monitoring.md](monitoring.md).
- `not ready`: the API's last log lines follow.

A drill left behind by a killed run is named in the error, with the command to remove it.

## Upgrading Postgres to a new major version

Minor versions (18.x) need nothing but `make prod-build && make prod-up`. A major version
cannot open the old data directory, so it is a backup and restore into a new volume:

1. `make prod-backup`, and note the key from `make prod-backups`.
2. `make prod-down`.
3. In `.env.prod`: `POSTGRES_IMAGE=postgres:19-alpine` and
   `POSTGRES_VOLUME=ppe-next2-prod_db-data-19`. The old volume stays, for rollback.
4. `make prod-build`. This also rebuilds the backup image on 19 (it needs `.github-token`).
5. Start the database alone, then restore into it:
   `env -i PATH="$PATH" docker compose -f docker-compose.prod.yml --env-file .env.prod up -d db`,
   then `make prod-restore CONFIRM=yes`.
6. `make prod-up`. `migrate` finds its bookkeeping restored and applies nothing new.
7. Check the app and System's Backups tab. Rolling back means restoring the two old values
   in `.env.prod` and `make prod-up`.

If step 4 is forgotten, the agent refuses to run an older `pg_dump` against the newer
server. The failed run, with that reason, shows on System's Backups tab.

## Costs (DigitalOcean, October 2026, before VAT)

| | per month |
| --- | --- |
| Droplet, Basic 2 GB (already running) | $12.00 |
| Spaces (250 GiB, 1 TiB transfer included, every bucket: backups and signed copies) | $5.00 |
| Optional: weekly Droplet Backups (whole disk, also keeps `.env.prod` and certificates) | $2.40 |
| **Total with Spaces** | **$17.00** ($19.40 with Droplet Backups) |

The backup agent needs no bigger droplet: it idles at a few MB of memory and a dump of
this database takes seconds.
