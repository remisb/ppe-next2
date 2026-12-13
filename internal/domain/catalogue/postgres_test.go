package catalogue

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/ppe-next2/internal/db/dbtest"
	"github.com/remisb/ppe-next2/internal/domain/size"
)

func newTestPool(t *testing.T) (*pgxpool.Pool, uuid.UUID) {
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
		t.Fatalf("truncate: %v", err)
	}
	actor := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, name, created_at, updated_at,
		created_by_user_id, updated_by_user_id) VALUES ($1, 'Actor', now(), now(), $1, $1)`, actor); err != nil {
		t.Fatalf("insert actor: %v", err)
	}
	return pool, actor
}

func TestPostgresCatalogue(t *testing.T) {
	pool, actor := newTestPool(t)
	svc := NewService(NewPostgresRepository(pool))
	ctx := context.Background()

	// The trousers start under "other", made Clothing for the test.
	if _, err := pool.Exec(ctx, `UPDATE catalogue_pictures SET size_group = 'CLOTHING' WHERE icon = 'other'`); err != nil {
		t.Fatal(err)
	}
	p := Params{Name: "Work trousers", PurchasePriceCents: i64(1900), AccountingPriceCents: i64(2500),
		ServicePeriodMonths: ip(12), Active: true, DisplayRank: ip(3)}
	i, err := svc.Create(ctx, p, all, actor)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := svc.Get(ctx, i.ID); *got.PurchasePriceCents != 1900 || *got.AccountingPriceCents != 2500 {
		t.Errorf("prices read back = %v, %v", got.PurchasePriceCents, got.AccountingPriceCents)
	}
	draft, err := svc.Create(ctx, Params{Name: "Helmet", Active: true}, all, actor)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := svc.Get(ctx, draft.ID)
	if got.PurchasePriceCents != nil || got.AccountingPriceCents != nil || got.ServicePeriodMonths != nil || got.Orderable() || got.Icon != IconOther {
		t.Errorf("draft item = %+v", got)
	}
	// The pictogram is stored and read back; the database refuses one the app cannot draw.
	if _, err := svc.Update(ctx, draft.ID, Params{Name: "Helmet", Active: true, Icon: IconHelmet}, all, actor); err != nil {
		t.Fatal(err)
	}
	if got, _ := svc.Get(ctx, draft.ID); got.Icon != IconHelmet {
		t.Errorf("icon = %q", got.Icon)
	}
	// The database has a picture for every pictogram the app draws, in Icons
	// order, and refuses an item with any other.
	pics, err := svc.Pictures(ctx)
	if err != nil || len(pics) != len(Icons) {
		t.Fatalf("pictures = %+v, err %v", pics, err)
	}
	for n, icon := range Icons {
		if pics[n].Icon != icon || pics[n].ID == uuid.Nil {
			t.Errorf("picture %d = %+v, want %q", n, pics[n], icon)
		}
		if _, err := pool.Exec(ctx, `UPDATE catalogue_items SET icon = $2 WHERE id = $1`, draft.ID, string(icon)); err != nil {
			t.Errorf("the database refused icon %q: %v", icon, err)
		}
	}
	if _, err := pool.Exec(ctx, `UPDATE catalogue_items SET icon = 'boot' WHERE id = $1`, draft.ID); err == nil {
		t.Error("the database accepted an unknown icon")
	}
	if _, err := pool.Exec(ctx, `UPDATE catalogue_items SET icon = 'helmet' WHERE id = $1`, draft.ID); err != nil {
		t.Fatal(err)
	}

	// An item's size group is its picture's, and follows it.
	if got, _ := svc.Get(ctx, i.ID); got.SizeGroup != size.GroupClothing || got.Icon != IconOther {
		t.Fatalf("other's size group = %q (icon %q)", got.SizeGroup, got.Icon)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), `UPDATE catalogue_pictures SET size_group = 'NONE' WHERE icon IN ('other', 'helmet')`)
	})
	pic, err := svc.UpdatePicture(ctx, IconHelmet, PictureParams{SizeGroup: size.GroupClothing}, actor)
	if err != nil || pic.SizeGroup != size.GroupClothing || pic.ItemCount != 1 {
		t.Fatalf("picture = %+v, err %v", pic, err)
	}
	if got, _ := svc.Get(ctx, draft.ID); got.SizeGroup != size.GroupClothing {
		t.Errorf("helmet item's size group = %q after its picture changed", got.SizeGroup)
	}
	var before, after string
	if err := pool.QueryRow(ctx, `SELECT before->>'size_group', after->>'size_group' FROM audit_events
		WHERE entity_type = $1 AND entity_id = $2 AND event = $3`, PictureEntity, pic.ID, EventPictureChanged).Scan(&before, &after); err != nil {
		t.Fatalf("picture event: %v", err)
	}
	if before != "NONE" || after != "CLOTHING" {
		t.Errorf("picture event %s -> %s", before, after)
	}
	if _, err := svc.UpdatePicture(ctx, IconHelmet, PictureParams{SizeGroup: size.GroupNone}, actor); err != nil {
		t.Fatal(err)
	}

	p.PurchasePriceCents, p.AccountingPriceCents = i64(2000), i64(2750)
	if _, err := svc.Update(ctx, i.ID, p, all, actor); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT before->>'accounting_price_cents', after->>'accounting_price_cents' FROM audit_events
		WHERE entity_id = $1 AND event = $2`, i.ID, EventPriceChanged).Scan(&before, &after); err != nil {
		t.Fatalf("price event: %v", err)
	}
	if before != "2500" || after != "2750" {
		t.Errorf("price event %s -> %s", before, after)
	}
	h, err := svc.PriceHistory(ctx, i.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(h) != 2 || h[0].Event != EventPriceChanged || *h[0].BeforeAccountingCents != 2500 || *h[0].AccountingPriceCents != 2750 ||
		*h[0].BeforePurchaseCents != 1900 || *h[0].PurchasePriceCents != 2000 ||
		*h[0].ServicePeriodMonths != 12 || *h[0].ByName != "Actor" || h[1].Event != EventCreated || *h[1].AccountingPriceCents != 2500 ||
		h[1].BeforeAccountingCents != nil || h[0].At.Before(h[1].At) {
		t.Errorf("price history = %+v", h)
	}

	// Events written before migration 0021 name the accounting price
	// unit_price_cents and have no purchase price; the history still reads them.
	legacy := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO audit_events (id, actor_user_id, event, entity_type, entity_id, occurred_at, before, after)
		VALUES ($1, $2, $3, $4, $5, now() + interval '1 minute', '{"unit_price_cents": 2400, "currency": "EUR", "service_period_months": 12}',
			'{"unit_price_cents": 2500, "currency": "EUR", "service_period_months": 12}')`,
		legacy, actor, EventPriceChanged, auditEntity, i.ID); err != nil {
		t.Fatalf("insert legacy event: %v", err)
	}
	h, _ = svc.PriceHistory(ctx, i.ID)
	if len(h) != 3 || *h[0].BeforeAccountingCents != 2400 || *h[0].AccountingPriceCents != 2500 ||
		h[0].PurchasePriceCents != nil || h[0].BeforePurchaseCents != nil {
		t.Errorf("legacy event in history = %+v", h)
	}

	if _, err := svc.SetActive(ctx, draft.ID, false, actor); err != nil {
		t.Fatal(err)
	}
	active, _ := svc.ListActive(ctx)
	if len(active) != 1 || active[0].ID != i.ID {
		t.Errorf("active = %+v", active)
	}
	// Move writes the ranks it changes and reads the new order back.
	order, err := svc.Move(ctx, draft.ID, &i.ID, actor)
	if err != nil || len(order) != 2 || order[0].ID != draft.ID || order[0].DisplayRank >= order[1].DisplayRank {
		t.Fatalf("order after Move = %+v, err %v", order, err)
	}
	if all, _ := svc.List(ctx); all[0].ID != draft.ID {
		t.Errorf("the moved item is not first when read again: %+v", all)
	}
	if _, err := svc.Create(ctx, Params{Name: "WORK TROUSERS"}, all, actor); !errors.Is(err, ErrNameTaken) {
		t.Errorf("duplicate err = %v", err)
	}
}

// An item's supplier reads with it while the supplier is live; a deleted one
// reads as none, and the foreign key refuses an unknown one.
func TestPostgresSupplier(t *testing.T) {
	pool, actor := newTestPool(t)
	svc := NewService(NewPostgresRepository(pool))
	ctx := context.Background()

	sup := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO suppliers (id, code, name, created_at, updated_at, created_by_user_id, updated_by_user_id)
		VALUES ($1, 'SUP-1', 'Darbo rūbai', now(), now(), $2, $2)`, sup, actor); err != nil {
		t.Fatal(err)
	}
	unknown := uuid.New()
	if _, err := svc.Create(ctx, Params{Name: "Boots", Active: true, SupplierID: &unknown}, all, actor); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unknown supplier: %v", err)
	}
	i, err := svc.Create(ctx, Params{Name: "Boots", Active: true, SupplierID: &sup}, all, actor)
	if err != nil {
		t.Fatal(err)
	}
	if i.SupplierID == nil || *i.SupplierID != sup || i.SupplierName == nil || *i.SupplierName != "Darbo rūbai" ||
		i.SupplierCode == nil || *i.SupplierCode != "SUP-1" {
		t.Fatalf("created with supplier %v %v %v", i.SupplierID, i.SupplierName, i.SupplierCode)
	}
	if _, err := pool.Exec(ctx, `UPDATE suppliers SET deleted_at = now(), deleted_by_user_id = $2 WHERE id = $1`, sup, actor); err != nil {
		t.Fatal(err)
	}
	got, err := svc.Get(ctx, i.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.SupplierID != nil || got.SupplierName != nil || got.SupplierCode != nil {
		t.Errorf("deleted supplier reads as %v %v %v", got.SupplierID, got.SupplierName, got.SupplierCode)
	}
}
