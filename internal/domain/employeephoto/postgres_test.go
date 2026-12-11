package employeephoto

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/ppe-next2/internal/db/dbtest"
	"github.com/remisb/ppe-next2/internal/files"
)

func pngBytes(t *testing.T, shade uint8) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for x := 0; x < 4; x++ {
		img.Set(x, 0, color.RGBA{shade, 0, 0, 255})
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func setup(t *testing.T) (*Service, *pgxpool.Pool, uuid.UUID, uuid.UUID) {
	t.Helper()
	dsn := dbtest.DSN(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `SET LOCAL ppe.allow_truncate = on; SET LOCAL identity.allow_truncate = on; TRUNCATE identity.users, identity.auth_events, users CASCADE`); err != nil {
		t.Fatal(err)
	}
	actor, emp := uuid.New(), uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, name, created_at, updated_at,
		created_by_user_id, updated_by_user_id) VALUES ($1, 'Actor', now(), now(), $1, $1)`, actor); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO employees (id, first_name, last_name, notes, created_at, updated_at,
		created_by_user_id, updated_by_user_id) VALUES ($1, 'Jonas', 'Petraitis', '', now(), now(), $2, $2)`, emp, actor); err != nil {
		t.Fatal(err)
	}
	dir, err := files.NewDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return NewService(NewPostgresRepository(pool), WithFiles(dir)), pool, emp, actor
}

func TestPostgresPhotoLifecycle(t *testing.T) {
	svc, pool, emp, actor := setup(t)
	ctx := context.Background()

	a, err := svc.Add(ctx, emp, Upload{FileName: "a.png", Data: pngBytes(t, 10)}, []string{UseReceipt, UseProfile, UseProfile}, actor)
	if err != nil {
		t.Fatal(err)
	}
	if !a.IsDefault || len(a.Uses) != 2 || a.Uses[0] != UseProfile {
		t.Errorf("first photo = %+v, want default with uses [profile receipt]", a)
	}
	b, err := svc.Add(ctx, emp, Upload{FileName: "b.png", Data: pngBytes(t, 20)}, nil, actor)
	if err != nil {
		t.Fatal(err)
	}
	if b.IsDefault || len(b.Uses) != 0 {
		t.Errorf("second photo = %+v, want not default, no uses", b)
	}

	if _, err := svc.Add(ctx, emp, Upload{FileName: "x.pdf", Data: []byte("%PDF-1.4 x")}, nil, actor); !errors.Is(err, ErrFileType) {
		t.Errorf("pdf: %v, want ErrFileType", err)
	}
	if _, err := svc.Add(ctx, emp, Upload{FileName: "a.png", Data: pngBytes(t, 1)}, []string{"selfie"}, actor); !errors.Is(err, ErrInvalid) {
		t.Errorf("unknown use: %v, want ErrInvalid", err)
	}
	if _, err := svc.Add(ctx, uuid.New(), Upload{FileName: "a.png", Data: pngBytes(t, 1)}, nil, actor); !errors.Is(err, ErrEmployeeNotFound) {
		t.Errorf("unknown employee: %v, want ErrEmployeeNotFound", err)
	}

	if _, err := svc.SetUses(ctx, emp, b.ID, []string{UseIDBadge, UseSizing}, actor); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetDefault(ctx, emp, b.ID, actor); err != nil {
		t.Fatal(err)
	}
	ps, err := svc.List(ctx, emp)
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 2 || ps[0].ID != b.ID || !ps[0].IsDefault || ps[1].IsDefault || len(ps[0].Uses) != 2 {
		t.Fatalf("after changes: %+v", ps)
	}
	var def *uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT (SELECT p.id FROM employee_photos p WHERE p.employee_id = e.id AND p.is_default AND p.deleted_at IS NULL) FROM employees e WHERE e.id = $1`, emp).Scan(&def); err != nil || def == nil || *def != b.ID {
		t.Errorf("default photo = %v, %v", def, err)
	}

	// Removing the default promotes the remaining photo.
	if err := svc.Remove(ctx, emp, b.ID, actor); err != nil {
		t.Fatal(err)
	}
	if ps, _ = svc.List(ctx, emp); len(ps) != 1 || ps[0].ID != a.ID || !ps[0].IsDefault {
		t.Errorf("after removing the default: %+v", ps)
	}
	if _, _, err := svc.Open(ctx, emp, b.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("open removed: %v, want ErrNotFound", err)
	}
	_, r, err := svc.Open(ctx, emp, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	r.Close()
	if err := svc.Remove(ctx, emp, a.ID, actor); err != nil {
		t.Fatal(err)
	}

	for ev, want := range map[string]int{EventAdded: 2, EventUsesChanged: 1, EventDefaultChanged: 3, EventRemoved: 2} {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_events WHERE entity_id = $1 AND event = $2`, emp, ev).Scan(&n); err != nil || n != want {
			t.Errorf("%s events = %d (%v), want %d", ev, n, err, want)
		}
	}
}

// An AI-coloured photo (ADR 0007, PR-6, PR-7): saved with the person's
// consent, marked, and never the ID badge's.
func TestPostgresAIColouredPhoto(t *testing.T) {
	svc, _, emp, actor := setup(t)
	ctx := context.Background()
	if _, err := svc.Add(ctx, emp, Upload{FileName: "ai.png", Data: pngBytes(t, 30), AIGenerated: true}, nil, actor); !errors.Is(err, ErrInvalid) {
		t.Errorf("without consent: %v, want ErrInvalid", err)
	}
	if _, err := svc.Add(ctx, emp, Upload{FileName: "ai.png", Data: pngBytes(t, 30), AIGenerated: true, ConsentBy: "verbal"}, []string{UseIDBadge}, actor); !errors.Is(err, ErrInvalid) {
		t.Errorf("as the ID badge's: %v, want ErrInvalid", err)
	}
	if _, err := svc.Add(ctx, emp, Upload{FileName: "plain.png", Data: pngBytes(t, 31), ConsentBy: "verbal"}, nil, actor); !errors.Is(err, ErrInvalid) {
		t.Errorf("consent on a plain photo: %v, want ErrInvalid", err)
	}
	p, err := svc.Add(ctx, emp, Upload{FileName: "ai.png", Data: pngBytes(t, 30), AIGenerated: true, ConsentBy: "written"}, []string{UseProfile}, actor)
	if err != nil {
		t.Fatal(err)
	}
	ps, err := svc.List(ctx, emp)
	if err != nil || len(ps) != 1 || !ps[0].AIGenerated || ps[0].Consent == nil || ps[0].Consent.By != "written" || ps[0].Consent.RecordedBy != actor {
		t.Fatalf("listed = %+v, %v", ps, err)
	}
	if _, err := svc.SetUses(ctx, emp, p.ID, []string{UseProfile, UseIDBadge}, actor); !errors.Is(err, ErrInvalid) {
		t.Errorf("made the ID badge's later: %v, want ErrInvalid", err)
	}
}

// Edit Photo (WARE-67): an edit is a new photo edited_from the original,
// which stays; the edit takes over the original's uses and default.
func TestPostgresEditPhoto(t *testing.T) {
	svc, pool, emp, actor := setup(t)
	ctx := context.Background()
	orig, err := svc.Add(ctx, emp, Upload{FileName: "jonas.png", Data: pngBytes(t, 40)}, []string{UseProfile, UseIDBadge}, actor)
	if err != nil {
		t.Fatal(err)
	}
	other, err := svc.Add(ctx, emp, Upload{FileName: "other.png", Data: pngBytes(t, 41)}, []string{UseSizing}, actor)
	if err != nil {
		t.Fatal(err)
	}

	edit, err := svc.Edit(ctx, emp, orig.ID, Upload{FileName: "blob", Data: pngBytes(t, 42)}, actor)
	if err != nil {
		t.Fatal(err)
	}
	if edit.EditedFrom == nil || *edit.EditedFrom != orig.ID || !edit.IsDefault || len(edit.Uses) != 2 || edit.FileName != "jonas edited.png" {
		t.Errorf("edit = %+v, want default, uses [profile id_badge], edited from the original, named jonas edited.png", edit)
	}
	ps, err := svc.List(ctx, emp)
	if err != nil || len(ps) != 3 || ps[0].ID != edit.ID {
		t.Fatalf("listed = %+v, %v; want three, the edit first as the default", ps, err)
	}
	for _, p := range ps {
		switch p.ID {
		case orig.ID:
			if p.IsDefault || len(p.Uses) != 0 || p.EditedFrom != nil {
				t.Errorf("original after the edit = %+v, want kept, not default, no uses", p)
			}
		case other.ID:
			if p.IsDefault || len(p.Uses) != 1 {
				t.Errorf("other photo = %+v, want left as it was", p)
			}
		}
	}
	// An edit of the edit is named once, and from a photo that is not the default leaves the default alone.
	again, err := svc.Edit(ctx, emp, other.ID, Upload{Data: pngBytes(t, 43)}, actor)
	if err != nil || again.IsDefault || len(again.Uses) != 1 || again.Uses[0] != UseSizing {
		t.Errorf("edit of a non-default photo = %+v, %v", again, err)
	}
	if twice, err := svc.Edit(ctx, emp, edit.ID, Upload{Data: pngBytes(t, 44)}, actor); err != nil || twice.FileName != "jonas edited.png" || !twice.IsDefault {
		t.Errorf("edit of the edit = %+v, %v", twice, err)
	}

	if _, err := svc.Edit(ctx, emp, orig.ID, Upload{Data: []byte("%PDF-1.4 x")}, actor); !errors.Is(err, ErrFileType) {
		t.Errorf("pdf: %v, want ErrFileType", err)
	}
	if _, err := svc.Edit(ctx, emp, orig.ID, Upload{}, actor); !errors.Is(err, ErrInvalid) {
		t.Errorf("empty: %v, want ErrInvalid", err)
	}
	if _, err := svc.Edit(ctx, emp, uuid.New(), Upload{Data: pngBytes(t, 45)}, actor); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown photo: %v, want ErrNotFound", err)
	}
	if err := svc.Remove(ctx, emp, other.ID, actor); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Edit(ctx, emp, other.ID, Upload{Data: pngBytes(t, 46)}, actor); !errors.Is(err, ErrNotFound) {
		t.Errorf("removed photo: %v, want ErrNotFound", err)
	}
	// Another employee's photo is not this employee's to edit.
	emp2 := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO employees (id, first_name, last_name, notes, created_at, updated_at,
		created_by_user_id, updated_by_user_id) VALUES ($1, 'Ona', 'Kazlauskienė', '', now(), now(), $2, $2)`, emp2, actor); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Edit(ctx, emp2, orig.ID, Upload{Data: pngBytes(t, 47)}, actor); !errors.Is(err, ErrNotFound) {
		t.Errorf("another employee's photo: %v, want ErrNotFound", err)
	}

	var editedFrom string
	if err := pool.QueryRow(ctx, `SELECT after->>'edited_from' FROM audit_events WHERE entity_id = $1 AND event = $2 ORDER BY occurred_at LIMIT 1`,
		emp, EventEdited).Scan(&editedFrom); err != nil || editedFrom != orig.ID.String() {
		t.Errorf("photo_edited's edited_from = %q, %v; want the original", editedFrom, err)
	}
	for ev, want := range map[string]int{EventEdited: 3, EventDefaultChanged: 3} {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_events WHERE entity_id = $1 AND event = $2`, emp, ev).Scan(&n); err != nil || n != want {
			t.Errorf("%s events = %d (%v), want %d", ev, n, err, want)
		}
	}
}

// An edit of an AI-coloured photo stays labelled, with the person's consent.
func TestPostgresEditAIColouredPhoto(t *testing.T) {
	svc, _, emp, actor := setup(t)
	ctx := context.Background()
	p, err := svc.Add(ctx, emp, Upload{FileName: "ai.png", Data: pngBytes(t, 50), AIGenerated: true, ConsentBy: "verbal"}, []string{UseProfile}, actor)
	if err != nil {
		t.Fatal(err)
	}
	edit, err := svc.Edit(ctx, emp, p.ID, Upload{Data: pngBytes(t, 51)}, actor)
	if err != nil {
		t.Fatal(err)
	}
	if !edit.AIGenerated || edit.Consent == nil || edit.Consent.By != "verbal" {
		t.Errorf("edit = %+v, want AI-coloured with verbal consent", edit)
	}
}
