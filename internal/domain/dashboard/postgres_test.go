package dashboard

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/ppe-next2/internal/db/dbtest"
	"github.com/remisb/ppe-next2/internal/domain/role"
	"github.com/remisb/ppe-next2/internal/domain/role/roletest"
)

// pgData is the fixture shared by the dashboard tests.
type pgData struct {
	pool                 *pgxpool.Pool
	now                  time.Time
	admin                uuid.UUID
	ona, jonas           uuid.UUID
	shoes, gloves, draft uuid.UUID
	o1, waitOld          uuid.UUID
}

// seedPG empties the database and seeds orders directly, as the order
// service would have stored them, around a fixed "now" of 15 September 2026.
func seedPG(t *testing.T) pgData {
	t.Helper()
	dsn := dbtest.DSN(t)
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`SET LOCAL ppe.allow_truncate = on; SET LOCAL identity.allow_truncate = on; TRUNCATE identity.users, identity.auth_events, users CASCADE`)

	now := utc("2026-09-15T10:00:00Z")
	admin, manager := uuid.New(), uuid.New()
	exec(`INSERT INTO users (id, email, name, password_hash, created_at, updated_at, created_by_user_id, updated_by_user_id)
		VALUES ($1, 'a@example.com', 'Admin', 'x', now(), now(), $1, $1),
		       ($2, 'm@example.com', 'Manager', 'x', now(), now(), $1, $1)`, admin, manager)
	// Who is active is identity's since A12-4b.
	exec(`INSERT INTO identity.users (id, email, name, created_at, updated_at)
		VALUES ($1, 'a@example.com', 'Admin', now(), now()), ($2, 'm@example.com', 'Manager', now(), now())`, admin, manager)
	// Roles and grants live in access, which the truncation does not reach.
	if err := roletest.Reset(ctx, pool); err != nil {
		t.Fatal(err)
	}
	for who, r := range map[uuid.UUID]uuid.UUID{admin: role.AdminID, manager: role.ManagerID} {
		if err := roletest.SeedGrants(ctx, pool, who, r); err != nil {
			t.Fatal(err)
		}
	}

	ona, jonas, gone := uuid.New(), uuid.New(), uuid.New()
	// Ona has every size; Jonas has no shoe size; gone is deleted.
	exec(`INSERT INTO employees (id, first_name, last_name, code, clothing_size, shoe_size, created_at, updated_at, created_by_user_id, updated_by_user_id)
		VALUES ($1, 'Ona', 'Kazlauskienė', 'W-1', 50, '39', now(), now(), $2, $2)`, ona, admin)
	exec(`INSERT INTO employees (id, first_name, last_name, height_cm, created_at, updated_at, created_by_user_id, updated_by_user_id)
		VALUES ($1, 'Jonas', 'Petraitis', 180, now(), now(), $2, $2)`, jonas, admin)
	exec(`INSERT INTO employees (id, first_name, last_name, clothing_size, shoe_size, created_at, updated_at, deleted_at,
			created_by_user_id, updated_by_user_id, deleted_by_user_id)
		VALUES ($1, 'Gone', 'Away', 54, '44', now(), now(), now(), $2, $2, $2)`, gone, admin)

	shoes, gloves, draft := uuid.New(), uuid.New(), uuid.New()
	exec(`INSERT INTO catalogue_items (id, name, icon, accounting_price_cents, service_period_months, created_at, updated_at, created_by_user_id, updated_by_user_id)
		VALUES ($1, 'Safety shoes', 'shoes', 5000, 12, now(), now(), $4, $4),
		       ($2, 'Gloves', 'gloves', 200, 1, now(), now(), $4, $4),
		       ($3, 'Helmet', 'helmet', NULL, 24, now(), now(), $4, $4)`, shoes, gloves, draft, admin)
	exec(`INSERT INTO item_sets (id, name, created_at, updated_at, created_by_user_id, updated_by_user_id)
		VALUES ($1, 'Starter', now(), now(), $2, $2)`, uuid.New(), admin)

	// These orders number their records 1, 2, …; orders a test adds later take
	// the sequence's, which starts far above them in a fresh database too.
	exec(`SELECT setval('order_record_seq', GREATEST(1000000, (SELECT last_value FROM order_record_seq)))`)
	seq := int64(0)
	type line struct {
		item      uuid.UUID
		name      string
		size      *string
		qty       int
		cents     int64
		months    int
		sizeGroup string
	}
	shoeLine := func(qty int) line { s := "39"; return line{shoes, "Safety shoes", &s, qty, 5000, 12, "SHOES"} }
	gloveLine := func(qty int) line { return line{gloves, "Gloves", nil, qty, 200, 1, "NONE"} }
	order := func(emp uuid.UUID, first string, orderedAt time.Time, givenAt *time.Time, method string, lines ...line) uuid.UUID {
		t.Helper()
		id := uuid.New()
		seq++
		if givenAt == nil {
			exec(`INSERT INTO orders (id, record_seq, employee_id, employee_first_name, employee_last_name, status, ordered_at,
					prepared_by_user_id, prepared_by_name, updated_at, receipt_text_version)
				VALUES ($1, $2, $3, $4, 'X', 'ORDERED', $5, $6, 'Admin', $5, '2026-09-v2')`, id, seq, emp, first, orderedAt, admin)
		} else {
			exec(`INSERT INTO orders (id, record_seq, employee_id, employee_first_name, employee_last_name, status, ordered_at,
					prepared_by_user_id, prepared_by_name, given_at, given_by_user_id, given_by_name, confirmation_method, updated_at,
					receipt_text_version)
				VALUES ($1, $2, $3, $4, 'X', 'GIVEN', $5, $6, 'Admin', $7, $6, 'Admin', $8, $7, '2026-09-v2')`, id, seq, emp, first, orderedAt, admin, *givenAt, method)
		}
		for i, l := range lines {
			exec(`INSERT INTO order_lines (id, order_id, line_no, catalogue_item_id, item_name, item_details, size_group, size, quantity,
					accounting_price_cents, currency, service_period_months)
				VALUES ($1, $2, $3, $4, $5, '', $6, $7, $8, $9, 'EUR', $10)`, uuid.New(), id, i+1, l.item, l.name, l.sizeGroup, l.size, l.qty, l.cents, l.months)
		}
		return id
	}
	at := func(s string) *time.Time { u := utc(s); return &u }

	// 1. Ona, a year ago: shoes given 2025-09-20, due 2026-09-20 (due soon).
	o1 := order(ona, "Ona", utc("2025-09-18T08:00:00Z"), at("2025-09-20T08:00:00Z"), "PAPER", shoeLine(1))
	// 2. Ona: gloves ordered in August, given 1 September (two days later), due 1 October; not a
	// replacement, because the order waiting since 14 September holds gloves for her.
	order(ona, "Ona", utc("2026-08-30T08:00:00Z"), at("2026-09-01T08:00:00Z"), "ELECTRONIC", gloveLine(10))
	// 3. Jonas: gloves given in July, overdue since August; the one line of a deleted employee's order does not count.
	order(jonas, "Jonas", utc("2026-07-01T08:00:00Z"), at("2026-07-02T08:00:00Z"), "ELECTRONIC", gloveLine(4))
	order(gone, "Gone", utc("2026-07-01T08:00:00Z"), at("2026-07-02T08:00:00Z"), "PAPER", gloveLine(1))
	// 4. Jonas: shoes given long ago and already reordered: not a replacement, but waiting.
	order(jonas, "Jonas", utc("2024-01-10T08:00:00Z"), at("2024-01-12T08:00:00Z"), "PAPER", shoeLine(1))
	waitOld := order(jonas, "Jonas", utc("2026-09-10T08:00:00Z"), nil, "", shoeLine(1))
	order(ona, "Ona", utc("2026-09-14T08:00:00Z"), nil, "", gloveLine(5))
	// Deleted orders count nowhere. Counted, this one would wait longest, raise
	// every ORDERED figure and mark Jonas's overdue gloves as reordered ...
	deleted := func(id uuid.UUID) {
		exec(`UPDATE orders SET deleted_at = now(), deleted_by_user_id = $2 WHERE id = $1`, id, manager)
	}
	deleted(order(jonas, "Jonas", utc("2026-09-01T08:00:00Z"), nil, "", gloveLine(3)))
	// ... and this one would add a September giving, top shoes and a newer pair
	// for Ona, so her shoes (order 1) would no longer be due.
	deleted(order(ona, "Ona", utc("2026-09-05T08:00:00Z"), at("2026-09-06T08:00:00Z"), "IN_PERSON", shoeLine(2)))

	return pgData{pool: pool, now: now, admin: admin, ona: ona, jonas: jonas, shoes: shoes, gloves: gloves, draft: draft, o1: o1, waitOld: waitOld}
}

// TestPostgresOverview checks every administrator figure against the fixture.
func TestPostgresOverview(t *testing.T) {
	d := seedPG(t)
	ctx := context.Background()
	pool, now, jonas, gloves, o1, waitOld := d.pool, d.now, d.jonas, d.gloves, d.o1, d.waitOld
	svc := NewService(NewPostgresRepository(pool), WithClock(func() time.Time { return now }))
	o, err := svc.Overview(ctx)
	if err != nil {
		t.Fatal(err)
	}

	a := o.Awaiting
	if a.Orders != 2 || a.ValueCents != 5000+1000 || len(a.Longest) != 2 || a.Longest[0].OrderID != waitOld ||
		a.Longest[0].Days != 5 || a.Longest[0].EmployeeName != "Jonas X" || a.Longest[0].ValueCents != 5000 || *a.OldestDays != 5 {
		t.Errorf("awaiting = %+v", a)
	}

	if len(o.Months) != Months {
		t.Fatalf("months = %d", len(o.Months))
	}
	sep, aug, jul, first := o.Months[11], o.Months[10], o.Months[9], o.Months[0]
	if sep.Month != "2026-09" || sep.OrderedOrders != 2 || sep.OrderedCents != 6000 || sep.GivenOrders != 1 || sep.GivenItems != 10 || sep.GivenCents != 2000 {
		t.Errorf("September = %+v", sep)
	}
	if aug.OrderedOrders != 1 || aug.OrderedCents != 2000 || aug.GivenOrders != 0 {
		t.Errorf("August = %+v", aug)
	}
	if jul.GivenOrders != 2 || jul.GivenItems != 5 || jul.GivenCents != 1000 {
		t.Errorf("July = %+v", jul)
	}
	// The window starts on 1 October 2025: order 1 (September 2025) is outside it.
	if first.Month != "2025-10" || first.OrderedOrders != 0 || first.GivenOrders != 0 {
		t.Errorf("first month = %+v", first)
	}
	// 1–15 August, to compare with 1–15 September: the order of 30 August is after it.
	if o.PreviousToDate != (Month{Month: "2026-08"}) || o.ThroughDay != 15 {
		t.Errorf("previous to date = %+v through %d", o.PreviousToDate, o.ThroughDay)
	}
	// The Replacements due screen lists the same two as the dashboard, soonest first.
	all, err := svc.Replacements(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if all.Overdue != 1 || all.DueSoon != 1 || len(all.Next) != 2 || all.Next[0].EmployeeID != jonas || !all.Next[0].Overdue || all.Next[1].OrderID != o1 {
		t.Errorf("replacements screen = %+v", all)
	}
	// On 1 October at 09:00 it is 1 September to 09:00, which holds order 2's giving at 08:00.
	oct := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	later, err := NewService(NewPostgresRepository(pool), WithClock(func() time.Time { return oct })).Overview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if later.PreviousToDate != (Month{Month: "2026-09", GivenOrders: 1, GivenItems: 10, GivenCents: 2000}) || later.ThroughDay != 1 {
		t.Errorf("previous to date on 1 October = %+v through %d", later.PreviousToDate, later.ThroughDay)
	}

	// Given in the last 90 days: orders 2 and both July ones; each took 1 or 2 days.
	c := o.Confirmation
	if c.Given != 3 || c.Electronic != 2 || c.Paper != 1 || c.InPerson != 0 || c.MedianDays == nil || *c.MedianDays != 1 {
		t.Errorf("confirmation = %+v (median %v)", c, c.MedianDays)
	}

	// Given since 1 October 2025: gloves 10 + 4 + 1.
	if len(o.TopItems) != 1 || o.TopItems[0].CatalogueItemID != gloves || o.TopItems[0].Quantity != 15 || o.TopItems[0].ValueCents != 3000 {
		t.Errorf("top items = %+v", o.TopItems)
	}

	r := o.Replacements
	if r.Overdue != 1 || r.DueSoon != 1 || len(r.Next) != 2 {
		t.Fatalf("replacements = %+v", r)
	}
	// Quantity is the quantity given last time, which a reorder starts from.
	if n := r.Next[0]; n.EmployeeID != jonas || n.CatalogueItemID != gloves || !n.Overdue || !n.DueAt.Equal(utc("2026-08-02T08:00:00Z")) || n.Quantity != 4 {
		t.Errorf("first replacement = %+v", n)
	}
	if n := r.Next[1]; n.OrderID != o1 || *n.Size != "39" || n.Quantity != 1 || n.Overdue || n.EmployeeCode == nil || *n.EmployeeCode != "W-1" || n.RecordNumber != "WE-000001" {
		t.Errorf("last replacement = %+v", n)
	}

	s := o.Setup
	if s.Employees != 2 || s.EmployeesMissingSizes != 1 || s.CatalogueActive != 3 || s.CatalogueUnpriced != 1 ||
		s.ItemSetsActive != 1 || s.Users != 2 || s.Admins != 1 {
		t.Errorf("setup = %+v", s)
	}
}

// TestPostgresManager checks the manager's figures against the same fixture,
// plus a price change, an inactive and an unordered item, and two item sets.
func TestPostgresManager(t *testing.T) {
	d := seedPG(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := d.pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	vest, plugs := uuid.New(), uuid.New()
	exec(`INSERT INTO catalogue_items (id, name, icon, accounting_price_cents, service_period_months, active, created_at, updated_at, created_by_user_id, updated_by_user_id)
		VALUES ($1, 'Old vest', 'vest', 1500, 12, FALSE, now(), now(), $3, $3),
		       ($2, 'Ear plugs', 'ear', 50, 1, TRUE, now(), now(), $3, $3)`, vest, plugs, d.admin)
	// Events written before migration 0021 name the accounting price
	// unit_price_cents and have no purchase price.
	legacyPrice := func(at string, before, after int64) {
		exec(`INSERT INTO audit_events (id, actor_user_id, event, entity_type, entity_id, occurred_at, before, after)
			VALUES ($1, $2, 'catalogue.price_changed', 'catalogue_item', $3, $4,
				jsonb_build_object('unit_price_cents', $5::bigint, 'currency', 'EUR', 'service_period_months', 12),
				jsonb_build_object('unit_price_cents', $6::bigint, 'currency', 'EUR', 'service_period_months', 18))`,
			uuid.New(), d.admin, d.shoes, utc(at), before, after)
	}
	legacyPrice("2025-01-01T08:00:00Z", 3500, 4000) // before the twelve months
	legacyPrice("2026-06-01T08:00:00Z", 4000, 5000)
	exec(`INSERT INTO audit_events (id, actor_user_id, event, entity_type, entity_id, occurred_at, before, after)
		VALUES ($1, $2, 'catalogue.price_changed', 'catalogue_item', $3, $4,
			jsonb_build_object('purchase_price_cents', NULL, 'accounting_price_cents', 5000, 'currency', 'EUR', 'service_period_months', 18),
			jsonb_build_object('purchase_price_cents', 3900, 'accounting_price_cents', 5000, 'currency', 'EUR', 'service_period_months', 18))`,
		uuid.New(), d.admin, d.shoes, utc("2026-07-01T08:00:00Z"))
	starter, clean := uuid.New(), uuid.New()
	exec(`INSERT INTO item_sets (id, name, created_at, updated_at, created_by_user_id, updated_by_user_id)
		VALUES ($1, 'Clean', now(), now(), $2, $2)`, clean, d.admin)
	exec(`INSERT INTO item_set_lines (item_set_id, catalogue_item_id, default_quantity, display_order)
		VALUES ($1, $2, 1, 0)`, clean, d.gloves)
	if err := d.pool.QueryRow(ctx, `SELECT id FROM item_sets WHERE name = 'Starter'`).Scan(&starter); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO item_set_lines (item_set_id, catalogue_item_id, default_quantity, display_order)
		VALUES ($1, $2, 1, 0), ($1, $3, 1, 1), ($1, $4, 1, 2)`, starter, d.shoes, d.draft, vest)

	svc := NewService(NewPostgresRepository(d.pool), WithClock(func() time.Time { return d.now }))
	o, err := svc.Manager(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if o.OnOrder != (OnOrder{Orders: 2, Items: 6, ValueCents: 6000}) {
		t.Errorf("on order = %+v", o.OnOrder)
	}
	if len(o.Months) != Months {
		t.Fatalf("months = %d", len(o.Months))
	}
	sep, aug, jul := o.Months[11], o.Months[10], o.Months[9]
	if sep != (OrderedMonth{Month: "2026-09", Orders: 2, Items: 6, ValueCents: 6000}) ||
		aug != (OrderedMonth{Month: "2026-08", Orders: 1, Items: 10, ValueCents: 2000}) ||
		jul != (OrderedMonth{Month: "2026-07", Orders: 2, Items: 5, ValueCents: 1000}) || o.Months[0].Orders != 0 {
		t.Errorf("months = %+v", o.Months)
	}
	if o.PreviousToDate != (OrderedMonth{Month: "2026-08"}) || o.ThroughDay != 15 {
		t.Errorf("previous to date = %+v through %d", o.PreviousToDate, o.ThroughDay)
	}
	// Since 1 October 2025: shoes 1 × €50 (the September 2025 pair is older), gloves 20 × €2.
	if s := o.SpendByItem; len(s) != 2 || s[0].CatalogueItemID != d.shoes || s[0].ValueCents != 5000 || s[1].Quantity != 20 || s[1].ValueCents != 4000 {
		t.Errorf("spend by item = %+v", s)
	}

	// Due by 14 December: Jonas's gloves (overdue) and Ona's shoes. Ona's gloves
	// and Jonas's shoes are on order again; Gone is deleted.
	f := o.Forecast
	if f.Items != 5 || f.EstimatedCents != 4*200+5000 || f.Unpriced != 0 || len(f.Lines) != 2 {
		t.Fatalf("forecast = %+v", f)
	}
	if l := f.Lines[0]; l.CatalogueItemID != d.gloves || l.Quantity != 4 || l.Overdue != 4 || l.Employees != 1 || *l.AccountingPriceCents != 200 {
		t.Errorf("gloves line = %+v", l)
	}
	if l := f.Lines[1]; l.CatalogueItemID != d.shoes || l.Overdue != 0 || *l.EstimatedCents != 5000 {
		t.Errorf("shoes line = %+v", l)
	}

	if p := o.PriceChanges; len(p) != 2 ||
		p[0].BeforePurchaseCents != nil || *p[0].AfterPurchaseCents != 3900 || *p[0].BeforeAccountingCents != 5000 || *p[0].AfterAccountingCents != 5000 ||
		p[1].ItemName != "Safety shoes" || *p[1].BeforeAccountingCents != 4000 || *p[1].AfterAccountingCents != 5000 ||
		p[1].BeforePurchaseCents != nil || p[1].AfterPurchaseCents != nil ||
		*p[1].BeforeServiceMonths != 12 || *p[1].AfterServiceMonths != 18 || *p[1].ByName != "Admin" {
		t.Errorf("price changes = %+v", p)
	}

	c := o.Catalogue
	if c.Active != 4 || c.Inactive != 1 || len(c.Unpriced) != 1 || c.Unpriced[0].ID != d.draft ||
		len(c.NotOrdered) != 1 || c.NotOrdered[0].ID != plugs {
		t.Errorf("catalogue = %+v", c)
	}
	if s := o.ItemSets; len(s) != 1 || s[0].ID != starter || s[0].Inactive != 1 || s[0].Unpriced != 1 {
		t.Errorf("item sets = %+v", s)
	}
	// Ona: 50 and 39. Jonas: 180 cm suggests 54, no shoe size. Gone (54) is deleted.
	if s := o.Sizes; s.Suggested != 1 || s.NoClothing != 0 || s.NoShoes != 1 || s.Shoes[0] != (SizeCount{Size: "39", Employees: 1}) ||
		len(s.Clothing) != 12 || s.Clothing[3] != (SizeCount{Size: "50", Employees: 1}) || s.Clothing[5] != (SizeCount{Size: "54", Employees: 1}) {
		t.Errorf("sizes = %+v", s)
	}
}

// TestPostgresEmployee checks the order preparer's figures: only their own
// orders, each waiting one with its link state, and the shared lists.
func TestPostgresEmployee(t *testing.T) {
	d := seedPG(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := d.pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	var manager uuid.UUID
	if err := d.pool.QueryRow(ctx, `SELECT id FROM users WHERE email = 'm@example.com'`).Scan(&manager); err != nil {
		t.Fatal(err)
	}
	order := func(emp, by uuid.UUID, orderedAt string, qty int, cents int64) uuid.UUID {
		t.Helper()
		id := uuid.New()
		exec(`INSERT INTO orders (id, employee_id, employee_first_name, employee_last_name, status, ordered_at,
				prepared_by_user_id, prepared_by_name, updated_at, receipt_text_version)
			VALUES ($1, $2, 'Ona', 'X', 'ORDERED', $3, $4, 'Someone', $3, '2026-09-v2')`, id, emp, utc(orderedAt), by)
		exec(`INSERT INTO order_lines (id, order_id, line_no, catalogue_item_id, item_name, item_details, size_group, size, quantity,
				accounting_price_cents, currency, service_period_months)
			VALUES ($1, $2, 1, $3, 'Helmet', '', 'NONE', NULL, $4, $5, 'EUR', 24)`, uuid.New(), id, d.draft, qty, cents)
		return id
	}
	helmet := order(d.ona, d.admin, "2026-09-12T08:00:00Z", 1, 3000)
	order(d.ona, manager, "2026-09-13T08:00:00Z", 2, 3000) // someone else's
	link := func(orderID uuid.UUID, created, expires string, revoked bool) {
		t.Helper()
		var rev *time.Time
		if revoked {
			r := utc(created).Add(time.Hour)
			rev = &r
		}
		exec(`INSERT INTO order_confirmations (id, order_id, method, token_hash, expires_at, revoked_at, created_at, created_by_user_id)
			VALUES ($1, $2, 'ELECTRONIC', $3, $4, $5, $6, $7)`, uuid.New(), orderID, uuid.NewString(), utc(expires), rev, utc(created), d.admin)
	}
	link(helmet, "2026-09-12T09:00:00Z", "2026-09-14T09:00:00Z", false) // expired
	var onaGloves uuid.UUID
	if err := d.pool.QueryRow(ctx, `SELECT id FROM orders WHERE status = 'ORDERED' AND employee_id = $1 AND prepared_by_user_id = $2
		AND id <> $3`, d.ona, d.admin, helmet).Scan(&onaGloves); err != nil {
		t.Fatal(err)
	}
	link(onaGloves, "2026-09-14T09:00:00Z", "2026-09-21T09:00:00Z", true)  // revoked for the next one
	link(onaGloves, "2026-09-14T10:00:00Z", "2026-09-21T10:00:00Z", false) // active

	svc := NewService(NewPostgresRepository(d.pool), WithClock(func() time.Time { return d.now }))
	o, err := svc.Employee(ctx, d.admin)
	if err != nil {
		t.Fatal(err)
	}

	a := o.Awaiting
	if a.Orders != 3 || a.Items != 7 || a.ValueCents != 9000 || a.NoLink != 1 || a.LinkExpired != 1 || *a.OldestDays != 5 || len(a.Longest) != 3 {
		t.Fatalf("awaiting = %+v", a)
	}
	if l := a.Longest[0]; l.OrderID != d.waitOld || l.Link != LinkNone || l.LinkExpiresAt != nil || l.Items != 1 {
		t.Errorf("first waiting = %+v", l)
	}
	if l := a.Longest[1]; l.OrderID != helmet || l.Link != LinkExpired || l.LinkExpiresAt != nil || l.ValueCents != 3000 {
		t.Errorf("second waiting = %+v", l)
	}
	if l := a.Longest[2]; l.OrderID != onaGloves || l.Link != LinkActive || !l.LinkExpiresAt.Equal(utc("2026-09-21T10:00:00Z")) {
		t.Errorf("third waiting = %+v", l)
	}

	if len(o.Months) != Months {
		t.Fatalf("months = %d", len(o.Months))
	}
	sep, aug, jul := o.Months[11], o.Months[10], o.Months[9]
	if sep != (MyMonth{Month: "2026-09", Ordered: 3, Given: 1, GivenItems: 10}) || aug != (MyMonth{Month: "2026-08", Ordered: 1}) ||
		jul != (MyMonth{Month: "2026-07", Ordered: 2, Given: 2, GivenItems: 5}) || o.Months[0] != (MyMonth{Month: "2025-10"}) {
		t.Errorf("months = %+v", o.Months)
	}
	if o.PreviousToDate != (MyMonth{Month: "2026-08"}) || o.ThroughDay != 15 {
		t.Errorf("previous to date = %+v through %d", o.PreviousToDate, o.ThroughDay)
	}

	if g := o.RecentlyGiven; len(g) != 5 || g[0].EmployeeID != d.ona || g[0].Method != "ELECTRONIC" || g[0].Items != 10 || g[0].ValueCents != 2000 ||
		!g[4].GivenAt.Equal(utc("2024-01-12T08:00:00Z")) {
		t.Errorf("recently given = %+v", g)
	}
	if r := o.Replacements; r.Overdue != 1 || r.DueSoon != 1 || len(r.Next) != 2 || r.Next[0].EmployeeID != d.jonas {
		t.Errorf("replacements = %+v", r)
	}
	if m := o.MissingSizes; m.Employees != 1 || len(m.List) != 1 || m.List[0] != (EmployeeMissingSize{
		EmployeeID: d.jonas, EmployeeName: "Jonas Petraitis", Shoes: true,
	}) {
		t.Errorf("missing sizes = %+v", m)
	}

	// Someone else sees only their own order.
	o, err = svc.Employee(ctx, manager)
	if err != nil {
		t.Fatal(err)
	}
	if o.Awaiting.Orders != 1 || o.Awaiting.Items != 2 || len(o.RecentlyGiven) != 0 || o.Months[11].Ordered != 1 {
		t.Errorf("other user = %+v", o.Awaiting)
	}
}
