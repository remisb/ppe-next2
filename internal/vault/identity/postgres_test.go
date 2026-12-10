package identity

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/ppe-next2/internal/db/dbtest"
)

// setup empties the package's database and answers the API's pool (ppe_app),
// the owner's and an actor.
func setup(t *testing.T) (app, owner *pgxpool.Pool, actor uuid.UUID) {
	t.Helper()
	dsn := dbtest.DSN(t)
	ctx := context.Background()
	owner, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(owner.Close)
	if _, err := owner.Exec(ctx, `SET LOCAL ppe.allow_truncate = on; SET LOCAL identity.allow_truncate = on;
		TRUNCATE identity.users, identity.auth_events, users, outbox.jobs CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	actor = uuid.New()
	if _, err := owner.Exec(ctx, `INSERT INTO users (id, name, created_at, updated_at, created_by_user_id, updated_by_user_id)
		VALUES ($1, 'Actor', now(), now(), $1, $1)`, actor); err != nil {
		t.Fatal(err)
	}
	return dbtest.AppPool(t, owner, dsn), owner, actor
}

func employee(t *testing.T, owner *pgxpool.Pool, actor uuid.UUID) uuid.UUID {
	t.Helper()
	id := uuid.New()
	if _, err := owner.Exec(context.Background(), `INSERT INTO employees (id, first_name, last_name, created_at, updated_at,
		created_by_user_id, updated_by_user_id) VALUES ($1, 'Ana', 'Žukauskaitė', now(), now(), $2, $2)`, id, actor); err != nil {
		t.Fatal(err)
	}
	return id
}

func random(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return b
}

func digest(s string) []byte {
	sum := sha256.Sum256([]byte(s))
	return sum[:]
}

var at = time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)

// person adds a person (in a transaction of their own) with a personal code's index.
func person(t *testing.T, app *pgxpool.Pool, employee, actor uuid.UUID, code []byte) {
	t.Helper()
	err := pgx.BeginFunc(context.Background(), app, func(tx pgx.Tx) error {
		return InsertPerson(context.Background(), tx, Person{EmployeeID: employee, CreatedAt: at, UpdatedAt: at, UpdatedByUserID: actor},
			Key{Sealed: random(60), KeyID: 1}, code)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// document is a new document of employee's with copies of sides.
func document(employee, actor uuid.UUID, kind, number string, sides ...string) Document {
	d := Document{ID: uuid.New(), EmployeeID: employee, Kind: kind, IssuingState: "LTU", ExpiresOn: "2031-05-01",
		FieldsSealed: random(120), NumberIndex: digest("number|LTU|" + number), CreatedAt: at, CreatedByUserID: actor}
	for _, s := range sides {
		id := uuid.New()
		d.Copies = append(d.Copies, Copy{ID: id, Side: s, ObjectKey: "personnel/" + employee.String() + "/" + id.String(),
			SHA256: digest(s + id.String()), Bytes: 1000})
	}
	return d
}

func insert(ctx context.Context, app *pgxpool.Pool, d Document) error {
	return pgx.BeginFunc(ctx, app, func(tx pgx.Tx) error { return InsertDocument(ctx, tx, d, "Ana Žukauskaitė") })
}

// The storage keeps what Personnel files writes and answers it back: the
// fields, the copies in side order, the key; a number is taken while its
// document is not removed (superseded ones keep it), as personnel's
// number_index was; removing frees it.
func TestPostgresIdentityDocuments(t *testing.T) {
	app, owner, actor := setup(t)
	ctx := context.Background()
	ana := employee(t, owner, actor)
	person(t, app, ana, actor, digest("personal_code|1"))

	issued := "2021-05-01"
	first := document(ana, actor, "id_card", "AB1", "front", "back", "portrait")
	first.IssuedOn = &issued
	if err := insert(ctx, app, first); err != nil {
		t.Fatal(err)
	}
	got, key, err := ReadDocument(ctx, app, first.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.FieldsSealed, first.FieldsSealed) || key.KeyID != 1 || len(key.Sealed) != 60 ||
		got.Kind != "id_card" || got.IssuingState != "LTU" || *got.IssuedOn != issued || got.ExpiresOn != "2031-05-01" || got.EmployeeID != ana {
		t.Errorf("read back %+v", got)
	}
	if sides := []string{got.Copies[0].Side, got.Copies[1].Side, got.Copies[2].Side}; !slices.Equal(sides, []string{"back", "front", "portrait"}) {
		t.Errorf("sides %v", sides)
	}
	for _, c := range got.Copies {
		i := slices.IndexFunc(first.Copies, func(w Copy) bool { return w.ID == c.ID })
		if i < 0 || !bytes.Equal(c.SHA256, first.Copies[i].SHA256) || c.ObjectKey != first.Copies[i].ObjectKey || c.Bytes != 1000 {
			t.Errorf("copy %+v", c)
		}
	}
	var typ, hash, text string
	var labels []string
	if err := owner.QueryRow(ctx, `SELECT d.type, d.labels, v.document_hash, t.state FROM vault.documents d
		JOIN vault.versions v ON v.document_id = d.id JOIN vault.version_text t ON t.version_id = v.id WHERE d.id = $1`, first.ID).
		Scan(&typ, &labels, &hash, &text); err != nil {
		t.Fatal(err)
	}
	if typ != "identity.id_card" || !slices.Equal(labels, []string{"personnel"}) || hash != Hash(first.Copies) || text != "skipped" {
		t.Errorf("row: %s %v %s %s", typ, labels, hash, text)
	}

	// The same number on a second document is refused; superseding keeps it taken.
	second := document(ana, actor, "id_card", "AB1", "front")
	if err := insert(ctx, app, second); !errors.Is(err, ErrNumberTaken) {
		t.Fatalf("second with the same number: %v", err)
	}
	if err := pgx.BeginFunc(ctx, app, func(tx pgx.Tx) error { return Supersede(ctx, tx, first.ID, at, actor) }); err != nil {
		t.Fatal(err)
	}
	if err := insert(ctx, app, second); !errors.Is(err, ErrNumberTaken) {
		t.Fatalf("after superseding: %v", err)
	}
	if ref, ok, err := DocumentByNumber(ctx, app, first.NumberIndex); err != nil || !ok || ref != (Ref{first.ID, ana}) {
		t.Errorf("by number: %v %v %v", ref, ok, err)
	}
	current, err := Documents(ctx, app, ana, "id_card", true, false)
	if err != nil || len(current) != 0 {
		t.Errorf("current: %v %v", current, err)
	}
	if err := pgx.BeginFunc(ctx, app, func(tx pgx.Tx) error { return SetOnEmployeeRecord(ctx, tx, first.ID, true, at, actor) }); err != nil {
		t.Fatal(err)
	}
	all, err := Documents(ctx, app, ana, "", false, true)
	if err != nil || len(all) != 1 || all[0].SupersededAt == nil || !all[0].OnEmployeeRecord || len(all[0].Copies) != 3 {
		t.Errorf("all: %+v %v", all, err)
	}

	// Removing frees the number; the removed document is gone from the reads.
	if err := pgx.BeginFunc(ctx, app, func(tx pgx.Tx) error { return Remove(ctx, tx, first.ID, at, actor) }); err != nil {
		t.Fatal(err)
	}
	if err := pgx.BeginFunc(ctx, app, func(tx pgx.Tx) error { return Remove(ctx, tx, first.ID, at, actor) }); !errors.Is(err, ErrNotFound) {
		t.Errorf("removed twice: %v", err)
	}
	if _, ok, _ := DocumentByNumber(ctx, app, first.NumberIndex); ok {
		t.Error("a removed document's number is still taken")
	}
	if _, _, err := ReadDocument(ctx, app, first.ID, false); !errors.Is(err, ErrNotFound) {
		t.Errorf("removed read: %v", err)
	}
	if err := insert(ctx, app, second); err != nil {
		t.Fatalf("the number again after removing: %v", err)
	}

	// A person's personal code: one each, never another's.
	if id, ok, err := PersonByPersonalCode(ctx, app, digest("personal_code|1")); err != nil || !ok || id != ana {
		t.Errorf("by personal code: %v %v %v", id, ok, err)
	}
	if err := pgx.BeginFunc(ctx, app, func(tx pgx.Tx) error {
		return AddPersonalCode(ctx, tx, ana, digest("personal_code|2"), at)
	}); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := PersonByPersonalCode(ctx, app, digest("personal_code|2")); ok {
		t.Error("a second personal code was added")
	}
	ben := employee(t, owner, actor)
	err = pgx.BeginFunc(ctx, app, func(tx pgx.Tx) error {
		return InsertPerson(ctx, tx, Person{EmployeeID: ben, CreatedAt: at, UpdatedAt: at, UpdatedByUserID: actor},
			Key{Sealed: random(60), KeyID: 1}, digest("personal_code|1"))
	})
	if !errors.Is(err, ErrPersonalCodeTaken) {
		t.Errorf("another's personal code: %v", err)
	}

	// Retention: the end day and hold, and who is retained.
	ended, until, reason := "2026-01-31", "2027-01-01", "Teismo byla"
	if err := pgx.BeginFunc(ctx, app, func(tx pgx.Tx) error {
		return SetRetention(ctx, tx, Person{EmployeeID: ana, EmploymentEndedOn: &ended, HoldUntil: &until, HoldReason: &reason, UpdatedAt: at, UpdatedByUserID: actor})
	}); err != nil {
		t.Fatal(err)
	}
	p, ok, err := ReadPerson(ctx, app, ana, false)
	if err != nil || !ok || *p.EmploymentEndedOn != ended || *p.HoldUntil != until || *p.HoldReason != reason {
		t.Errorf("person %+v %v %v", p, ok, err)
	}
	retained, err := RetainedPeople(ctx, app)
	if err != nil || len(retained) != 1 || retained[0].EmployeeID != ana || retained[0].EndedOn != ended || *retained[0].HoldUntil != until {
		t.Errorf("retained %+v %v", retained, err)
	}
}

// Hash and HashSQL agree, none, one and every side, so migration 0086's
// versions hash as the code's do.
func TestPostgresIdentityHashAgreesWithSQL(t *testing.T) {
	_, owner, _ := setup(t)
	ana := uuid.New()
	for _, sides := range [][]string{nil, {"page"}, {"portrait", "front", "back"}, {"page", "portrait"}} {
		copies := document(ana, ana, "passport", "X", sides...).Copies
		var rows [][]any
		for _, c := range copies {
			rows = append(rows, []any{c.Side, c.SHA256})
		}
		var got string
		err := pgx.BeginFunc(context.Background(), owner, func(tx pgx.Tx) error {
			if _, err := tx.Exec(context.Background(), `CREATE TEMP TABLE c (side text, sha256 bytea) ON COMMIT DROP`); err != nil {
				return err
			}
			if _, err := tx.CopyFrom(context.Background(), pgx.Identifier{"c"}, []string{"side", "sha256"}, pgx.CopyFromRows(rows)); err != nil {
				return err
			}
			return tx.QueryRow(context.Background(), `SELECT `+HashSQL+` FROM c`).Scan(&got)
		})
		if err != nil {
			t.Fatal(err)
		}
		if want := Hash(copies); got != want {
			t.Errorf("%v: SQL %s, Go %s", sides, got, want)
		}
	}
	if Hash(nil) != "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855" {
		t.Errorf("no copies hash %s, want the empty string's", Hash(nil))
	}
}

// Two saves of the same number at once, and two people with the same
// personal code at once: one wins, the other is told (the A16-1 race tests'
// rule, here at the storage).
func TestPostgresIdentityRaces(t *testing.T) {
	app, owner, actor := setup(t)
	ctx := context.Background()
	for round := range 5 {
		a, b := employee(t, owner, actor), employee(t, owner, actor)
		code := digest("personal_code|race" + string(rune('a'+round)))
		var wg sync.WaitGroup
		errs := make([]error, 2)
		for i, who := range []uuid.UUID{a, b} {
			wg.Go(func() {
				errs[i] = pgx.BeginFunc(ctx, app, func(tx pgx.Tx) error {
					return InsertPerson(ctx, tx, Person{EmployeeID: who, CreatedAt: at, UpdatedAt: at, UpdatedByUserID: actor},
						Key{Sealed: random(60), KeyID: 1}, code)
				})
			})
		}
		wg.Wait()
		if (errs[0] == nil) == (errs[1] == nil) || !errors.Is(errors.Join(errs...), ErrPersonalCodeTaken) {
			t.Fatalf("personal code race: %v", errs)
		}
		// Both people for the numbers' race.
		for i, who := range []uuid.UUID{a, b} {
			if errs[i] != nil {
				person(t, app, who, actor, nil)
			}
		}
		number := "R" + string(rune('A'+round))
		for i, who := range []uuid.UUID{a, b} {
			d := document(who, actor, "passport", number, "page")
			wg.Go(func() { errs[i] = insert(ctx, app, d) })
		}
		wg.Wait()
		if (errs[0] == nil) == (errs[1] == nil) || !errors.Is(errors.Join(errs...), ErrNumberTaken) {
			t.Fatalf("number race: %v", errs)
		}
	}
}

func count(t *testing.T, owner *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := owner.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Shredding a person deletes every row of theirs, removed documents too, as
// Personnel files' shredding does, and answers their copies' keys; not while
// held through the day, not another person's; the vault's own shredding
// refuses an identity document.
func TestPostgresShredPerson(t *testing.T) {
	app, owner, actor := setup(t)
	ctx := context.Background()
	ana, ben := employee(t, owner, actor), employee(t, owner, actor)
	person(t, app, ana, actor, digest("personal_code|ana"))
	person(t, app, ben, actor, digest("personal_code|ben"))
	one, two := document(ana, actor, "id_card", "A1", "front", "back"), document(ana, actor, "passport", "A2", "page")
	kept := document(ben, actor, "passport", "B1", "page")
	for _, d := range []Document{one, two, kept} {
		if err := insert(ctx, app, d); err != nil {
			t.Fatal(err)
		}
	}
	if err := pgx.BeginFunc(ctx, app, func(tx pgx.Tx) error { return Remove(ctx, tx, two.ID, at, actor) }); err != nil {
		t.Fatal(err)
	}
	// A kept scan saved as one of Ana's documents (its foreign key points at
	// vault.documents since 0086): shredding her erases it too.
	scanKey := "personnel-scans/" + uuid.NewString()
	if _, err := owner.Exec(ctx, `INSERT INTO personnel.scans (id, created_by_user_id, created_at, expires_at, object_key, bytes,
		sha256, sealed_key, key_id, sealed_meta, pages, state, document_id, employee_id)
		VALUES (gen_random_uuid(), $1, $2::timestamptz, $2::timestamptz + interval '1 day', $3, 100, sha256('scan'::bytea), $4, 1, $4, 1, 'saved', $5, $6)`,
		actor, at, scanKey, bytes.Repeat([]byte{1}, 40), one.ID, ana); err != nil {
		t.Fatal(err)
	}

	var pgErr *pgconn.PgError
	if _, err := app.Exec(ctx, `SELECT vault.shred_document($1, now(), current_date)`, one.ID); !errors.As(err, &pgErr) {
		t.Errorf("shred_document on an identity document: %v", err)
	}

	until, reason := "2026-12-31", "Byla"
	held := Person{EmployeeID: ana, HoldUntil: &until, HoldReason: &reason, UpdatedAt: at, UpdatedByUserID: actor}
	if err := pgx.BeginFunc(ctx, app, func(tx pgx.Tx) error { return SetRetention(ctx, tx, held) }); err != nil {
		t.Fatal(err)
	}
	shred := func(day string) ([]string, int, error) {
		var keys []string
		var n int
		err := pgx.BeginFunc(ctx, app, func(tx pgx.Tx) (err error) {
			keys, n, err = Shred(ctx, tx, ana, day)
			return err
		})
		return keys, n, err
	}
	if _, _, err := shred("2026-12-31"); !errors.Is(err, ErrHeld) {
		t.Errorf("held through the day: %v", err)
	}
	if _, err := app.Exec(ctx, `SELECT vault.shred_person($1, '2026-12-31')`, ana); err == nil {
		t.Error("shred_person ran on a held person")
	}
	if _, err := app.Exec(ctx, `SELECT vault.shred_person($1, NULL)`, ana); err == nil {
		t.Error("shred_person ran with no day")
	}
	// A number index naming another person but pointing at Ana's document
	// does not block her shredding: it goes with the document.
	if _, err := owner.Exec(ctx, `UPDATE vault.blind_indexes SET employee_id = $1 WHERE document_id = $2`, ben, one.ID); err != nil {
		t.Fatal(err)
	}
	keys, n, err := shred("2027-01-01")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{one.Copies[0].ObjectKey, one.Copies[1].ObjectKey, two.Copies[0].ObjectKey, scanKey}
	slices.Sort(keys)
	slices.Sort(want)
	if n != 2 || !slices.Equal(keys, want) {
		t.Errorf("shredded %d, keys %v, want 2 and %v", n, keys, want)
	}
	for table, sql := range map[string]string{
		"people":           `SELECT count(*) FROM vault.people WHERE employee_id = $1`,
		"person_keys":      `SELECT count(*) FROM vault.person_keys WHERE employee_id = $1`,
		"blind_indexes":    `SELECT count(*) FROM vault.blind_indexes WHERE employee_id = $1`,
		"documents":        `SELECT count(*) FROM vault.documents WHERE person_id = $1`,
		"links":            `SELECT count(*) FROM vault.links WHERE subject_id = $1`,
		"identity_details": `SELECT count(*) FROM vault.identity_details i LEFT JOIN vault.documents d ON d.id = i.document_id WHERE d.id IS NULL OR d.person_id = $1`,
		"versions":         `SELECT count(*) FROM vault.versions v LEFT JOIN vault.documents d ON d.id = v.document_id WHERE d.id IS NULL OR d.person_id = $1`,
		"files":            `SELECT count(*) FROM vault.files f LEFT JOIN vault.versions v ON v.id = f.version_id WHERE v.id IS NULL AND $1::uuid IS NOT NULL`,
		"version_text":     `SELECT count(*) FROM vault.version_text t LEFT JOIN vault.versions v ON v.id = t.version_id WHERE v.id IS NULL AND $1::uuid IS NOT NULL`,
		"scans":            `SELECT count(*) FROM personnel.scans WHERE employee_id = $1`,
	} {
		if got := count(t, owner, sql, ana); got != 0 {
			t.Errorf("%s: %d rows of Ana's left", table, got)
		}
	}
	if got := count(t, owner, `SELECT count(*) FROM vault.documents WHERE person_id = $1`, ben); got != 1 {
		t.Errorf("Ben's documents: %d", got)
	}
	if _, _, err := ReadDocument(ctx, app, kept.ID, false); err != nil {
		t.Errorf("Ben's document: %v", err)
	}
	// Again: nothing to do for someone with no row.
	if keys, n, err := shred("2027-01-01"); err != nil || n != 0 || len(keys) != 0 {
		t.Errorf("shred again: %v %d %v", keys, n, err)
	}
}

// What 0085's checks hold an identity row to: sealed per person, no number or
// title of its own, an expiry, the label personnel alone; an identity type
// only with a person, a person only with an identity type; a copy only as a
// sealed JPEG, one per side.
func TestPostgresIdentityChecks(t *testing.T) {
	app, owner, actor := setup(t)
	ctx := context.Background()
	ana := employee(t, owner, actor)
	person(t, app, ana, actor, nil)
	d := document(ana, actor, "passport", "C1", "page")
	if err := insert(ctx, app, d); err != nil {
		t.Fatal(err)
	}
	other := uuid.New()
	if _, err := owner.Exec(ctx, `INSERT INTO vault.documents (id, type, title, origin, created_at, created_by_user_id,
		updated_at, updated_by_user_id, labels) VALUES ($1, 'invoice', 'Sąskaita', 'uploaded', now(), $2, now(), $2, '{vault}')`, other, actor); err != nil {
		t.Fatal(err)
	}
	for what, sql := range map[string]string{
		"a number":            `UPDATE vault.documents SET number = 'X1' WHERE id = $1`,
		"a title":             `UPDATE vault.documents SET title = 'Pasas' WHERE id = $1`,
		"no expiry":           `UPDATE vault.documents SET valid_until = NULL WHERE id = $1`,
		"a hold of its own":   `UPDATE vault.documents SET hold_until = '2030-01-01', hold_reason = 'x' WHERE id = $1`,
		"retain_until":        `UPDATE vault.documents SET retain_until = '2030-01-01' WHERE id = $1`,
		"another label":       `UPDATE vault.documents SET labels = '{vault}' WHERE id = $1`,
		"unsealed":            `UPDATE vault.documents SET sealed = false WHERE id = $1`,
		"another type":        `UPDATE vault.documents SET type = 'invoice' WHERE id = $1`,
		"a sealed title":      `UPDATE vault.documents SET title_sealed = '\x00' WHERE id = $1`,
		"a person on another": `UPDATE vault.documents SET person_id = (SELECT person_id FROM vault.documents WHERE id = $1) WHERE id = '` + other.String() + `'`,
	} {
		var pgErr *pgconn.PgError
		if _, err := owner.Exec(ctx, sql, d.ID); !errors.As(err, &pgErr) || pgErr.Code != "23514" {
			t.Errorf("%s: %v, want a check violation", what, err)
		}
	}
	for what, sql := range map[string]string{
		"a PNG copy":      `INSERT INTO vault.files (id, version_id, role, object_key, file_name, content_type, size_bytes, sha256, sealed, created_at, created_by_user_id) VALUES (gen_random_uuid(), $1, 'front', 'k1', 'front.png', 'image/png', 1, repeat('a', 64), true, now(), $2)`,
		"an open copy":    `INSERT INTO vault.files (id, version_id, role, object_key, file_name, content_type, size_bytes, sha256, sealed, created_at, created_by_user_id) VALUES (gen_random_uuid(), $1, 'front', 'k2', 'front.jpg', 'image/jpeg', 1, repeat('a', 64), false, now(), $2)`,
		"a second page":   `INSERT INTO vault.files (id, version_id, role, object_key, file_name, content_type, size_bytes, sha256, sealed, created_at, created_by_user_id) VALUES (gen_random_uuid(), $1, 'page', 'k3', 'page.jpg', 'image/jpeg', 1, repeat('a', 64), true, now(), $2)`,
		"an unknown side": `INSERT INTO vault.files (id, version_id, role, object_key, file_name, content_type, size_bytes, sha256, sealed, created_at, created_by_user_id) VALUES (gen_random_uuid(), $1, 'inside', 'k4', 'inside.jpg', 'image/jpeg', 1, repeat('a', 64), true, now(), $2)`,
	} {
		if _, err := owner.Exec(ctx, sql, d.ID, actor); err == nil {
			t.Errorf("%s was written", what)
		}
	}
}

// Only shred_person deletes identity rows, so nothing else may point at
// vault.documents unless shred_person clears it or it cannot reach an
// identity document. A new reference fails here until shred_person (0085's
// successor) handles it.
func TestPostgresNothingElsePointsAtIdentityDocuments(t *testing.T) {
	_, owner, _ := setup(t)
	rows, err := owner.Query(context.Background(), `SELECT conrelid::regclass::text FROM pg_constraint
		WHERE contype = 'f' AND confrelid = 'vault.documents'::regclass ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		// Not for an identity document: it has no key of its own (0085's
		// checks) and is never rendered (its type is uploaded only); no code
		// sets parent_id, and were one to point at an identity document,
		// shred_person would fail on the foreign key rather than leave it.
		"vault.document_keys", "vault.documents", "vault.renders",
		// Cleared by shred_person.
		"vault.blind_indexes", "vault.identity_details", "vault.links", "vault.versions",
		// Kept scans saved as a document (0086); shred_person deletes them first.
		"personnel.scans",
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("tables referencing vault.documents: %v, want %v", got, want)
	}
}

// vault.rewrap_person_key replaces a key only while it is still the old one
// under another master key, as the vault's document keys are rewrapped.
func TestPostgresRewrapPersonKey(t *testing.T) {
	app, owner, actor := setup(t)
	ctx := context.Background()
	ana := employee(t, owner, actor)
	person(t, app, ana, actor, nil)
	var old []byte
	if err := owner.QueryRow(ctx, `SELECT sealed_key FROM vault.person_keys WHERE employee_id = $1`, ana).Scan(&old); err != nil {
		t.Fatal(err)
	}
	next := random(60)
	var wrote bool
	if err := app.QueryRow(ctx, `SELECT vault.rewrap_person_key($1, $2, 2::smallint, $3)`, ana, next, old).Scan(&wrote); err != nil || !wrote {
		t.Fatalf("rewrap: %v %v", wrote, err)
	}
	if err := app.QueryRow(ctx, `SELECT vault.rewrap_person_key($1, $2, 3::smallint, $3)`, ana, random(60), old).Scan(&wrote); err != nil || wrote {
		t.Errorf("rewrap from a stale key wrote: %v %v", wrote, err)
	}
	table := PersonKeys(app)
	if table.SelectSQL == "" || table.ReplaceSQL == "" {
		t.Error("no rewrap table")
	}
	page, err := table.NotUnder(ctx, 2, "", 10)
	if err != nil || len(page) != 0 {
		t.Errorf("keys not under 2: %v %v", page, err)
	}
}
