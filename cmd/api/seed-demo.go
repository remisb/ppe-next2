package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/remisb/foundation/kit"

	"github.com/remisb/ppe-next2/internal/domain/asset"
	"github.com/remisb/ppe-next2/internal/domain/catalogue"
	"github.com/remisb/ppe-next2/internal/domain/company"
	"github.com/remisb/ppe-next2/internal/domain/employee"
	"github.com/remisb/ppe-next2/internal/domain/itemset"
	"github.com/remisb/ppe-next2/internal/domain/order"
	"github.com/remisb/ppe-next2/internal/domain/role"
	"github.com/remisb/ppe-next2/internal/domain/settings"
	"github.com/remisb/ppe-next2/internal/domain/supplier"
	"github.com/remisb/ppe-next2/internal/domain/user"
	"github.com/remisb/ppe-next2/internal/files"
	"github.com/remisb/ppe-next2/internal/vault"
	vaultdoc "github.com/remisb/ppe-next2/internal/vault/document"
	vaulttemplate "github.com/remisb/ppe-next2/internal/vault/template"
)

// seedClock is the clock every seeding service reads. Moving it back lets the
// demo have a history (orders months old, with usage time) while every row
// still goes through the services: validation, audit events, snapshots and
// record numbers are the real ones.
type seedClock struct{ t time.Time }

func (c *seedClock) now() time.Time { return c.t }

// daysAgo sets the clock to n days before start, at 09:30 organisation time.
func (c *seedClock) daysAgo(start time.Time, loc *time.Location, n int) {
	d := start.In(loc).AddDate(0, 0, -n)
	c.t = time.Date(d.Year(), d.Month(), d.Day(), 9, 30, 0, 0, loc).UTC()
}

// seedDemo fills an empty development database with demo data: a catalogue
// (one item without a price, one inactive), item sets, employees (one without
// a shoe size, one without a clothing size), orders in every state, and
// company assets (SIM cards in each status, equipment and furniture, given,
// returned and one not returned), each made through the domain services as
// the seed admin.
//
// It refuses a database that already has catalogue items or employees, so it
// can never mix demo rows into real ones; empty the database to re-seed.
func seedDemo(ctx context.Context, pool *pgxpool.Pool, users *user.Service, cfg config, loc *time.Location, logger *slog.Logger) error {
	admin, err := users.ByEmail(ctx, cfg.SeedUserEmail)
	if errors.Is(err, user.ErrNotFound) {
		return fmt.Errorf("seed admin %s not found: run -seed-admin first", cfg.SeedUserEmail)
	}
	if err != nil {
		return err
	}

	// Signed copies go where the API keeps them; without a store the demo has none.
	store, err := files.Open(cfg.FilesTarget, cfg.FilesAccessKey, cfg.FilesSecretKey)
	if err != nil {
		return err
	}

	// PIN and PUK are sealed with the API's key; without one the demo's cards have none.
	assetOpts := []asset.Option{}
	if cfg.SIMCodesKey != "" {
		keys, err := simCodesKeyring(cfg)
		if err != nil {
			return err
		}
		assetOpts = append(assetOpts, asset.WithSealer(keys))
	}

	clock := &seedClock{}
	start := time.Now()
	clock.daysAgo(start, loc, 150)
	var (
		companies = company.NewService(company.NewPostgresRepository(pool), company.WithClock(clock.now))
		employees = employee.NewService(employee.NewPostgresRepository(pool), employee.WithClock(clock.now),
			employee.WithCompanies(employeeCompanies{companies}))
		suppliers = supplier.NewService(supplier.NewPostgresRepository(pool), supplier.WithClock(clock.now))
		items     = catalogue.NewService(catalogue.NewPostgresRepository(pool), catalogue.WithClock(clock.now))
		sets      = itemset.NewService(itemset.NewPostgresRepository(pool), catalogueChecker{items}, itemset.WithClock(clock.now))
		orders    = order.NewService(order.NewPostgresRepository(pool), order.Readers{
			Employees: orderEmployees{employees},
			Catalogue: orderCatalogue{items},
			ItemSets:  orderItemSets{sets},
		}, order.WithLocation(loc), order.WithConfirmTTL(cfg.ConfirmTTL), order.WithClock(clock.now))
		assets = asset.NewService(asset.NewPostgresRepository(pool), append([]asset.Option{asset.WithLocation(loc), asset.WithClock(clock.now)}, assetOpts...)...)
	)

	// The Document Vault: signed copies are kept there, forms and records
	// archived there (as the worker would, here at once) and documents
	// uploaded to it; templates are its documents' (ADR 0008).
	vaultDocs := vaultdoc.NewService(vaultdoc.NewPostgresRepository(pool),
		vaultSubjects{employees: employees, companies: companies, assets: assets, suppliers: suppliers, orders: orders},
		vaultdoc.WithFiles(store), vaultdoc.WithClock(clock.now), vaultdoc.WithLocation(loc),
		vaultdoc.WithEmployments(vaultEmployments{employees}), vaultdoc.WithRecords(vaultRecords{assets: assets, orders: orders, loc: loc}))
	asset.WithSignedForms(assetSignedForms{vaultDocs})(assets)
	templates := vaulttemplate.NewService(vaulttemplate.NewPostgresRepository(pool), vaulttemplate.WithFiles(store), vaulttemplate.WithClock(clock.now))

	existingItems, err := items.List(ctx)
	if err != nil {
		return err
	}
	existingEmployees, err := employees.List(ctx)
	if err != nil {
		return err
	}
	if len(existingItems) > 0 || len(existingEmployees) > 0 {
		return fmt.Errorf("refusing to seed: the database already has %d catalogue items and %d employees", len(existingItems), len(existingEmployees))
	}

	// The companies employees are employed by; the first is the default.
	home, err := companies.Create(ctx, company.Params{Code: "PV", Name: "UAB Pavyzdys", CompanyCode: "300000100", VATCode: "LT100000001017",
		Address: "Gedimino pr. 1", City: "Vilnius", PostalCode: "01103", Country: "LT"}, admin.ID)
	if err != nil {
		return fmt.Errorf("company: %w", err)
	}
	other, err := companies.Create(ctx, company.Params{Code: "PVS", Name: "UAB Pavyzdys Statyba", CompanyCode: "300000200",
		City: "Kaunas", Country: "LT"}, admin.ID)
	if err != nil {
		return fmt.Errorf("company: %w", err)
	}

	s := seeder{ctx: ctx, actor: admin.ID, employer: &home.ID, suppliers: suppliers, items: items, employees: employees, sets: sets, orders: orders, assets: assets,
		today: func() string { return clock.now().In(loc).Format(time.DateOnly) }}

	// Suppliers, made-up companies; each item below names the one chosen before it.
	clothing := s.supplierOf(supplier.Params{Code: "DR-01", Name: "UAB Darbo rūbai", CompanyCode: "300000001", VATCode: "LT100000000017",
		Address: "Pramonės g. 12", City: "Vilnius", PostalCode: "LT-11115", Country: "LT", ContactPerson: "Rasa Petrauskienė",
		Email: "uzsakymai@darborubai.example", Phone: "+370 600 11111", Website: "https://darborubai.example",
		BankAccount: "LT121000011101001000", Notes: "Orders by email; delivery in 5 working days."})
	safety := s.supplierOf(supplier.Params{Code: "AP-02", Name: "UAB Apsaugos priemonės", CompanyCode: "300000002", VATCode: "LT100000000028",
		Address: "Savanorių pr. 40", City: "Kaunas", PostalCode: "LT-44255", Country: "LT", ContactPerson: "Tomas Jonaitis",
		Email: "prekyba@apsauga.example", Phone: "+370 600 22222"})
	footwear := s.supplierOf(supplier.Params{Code: "DA-03", Name: "SIA Darba apavs", CompanyCode: "40000000003", VATCode: "LV40000000003",
		Address: "Brīvības iela 101", City: "Rīga", PostalCode: "LV-1001", Country: "LV", Email: "orders@darbaapavs.example"})

	// Catalogue, in the manual's default order; each item's size group is its
	// picture's (migration 0036). Purchase price, then accounting price, in cents.
	s.supplier = footwear
	shoes := s.item("Safety shoes", "S3 SRC, steel toe cap", ptr[int64](4200), 5490, 12, 10, catalogue.IconShoes)
	s.supplier = clothing
	jacket := s.item("Work jacket", "Polyester/cotton, reflective strips", ptr[int64](6150), 7900, 24, 20, catalogue.IconJacket)
	trousers := s.item("Work trousers", "Knee-pad pockets", ptr[int64](3480), 4550, 12, 30, catalogue.IconTrousers)
	s.supplier = safety
	gloves := s.item("Protective gloves", "Nitrile-coated, pair", ptr[int64](245), 320, 1, 40, catalogue.IconGloves)
	helmet := s.item("Safety helmet", "EN 397, adjustable", ptr[int64](1390), 1800, 36, 50, catalogue.IconHelmet)
	s.supplier = clothing
	vest := s.item("Hi-vis vest", "Class 2, yellow", ptr[int64](720), 990, 12, 60, catalogue.IconVest)
	s.supplier = safety
	glasses := s.item("Safety glasses", "Anti-fog, clear lens", ptr[int64](480), 650, 12, 70, catalogue.IconGlasses)
	// No purchase price: optional, so it can still be ordered.
	s.item("Ear defenders", "SNR 30 dB", nil, 2200, 24, 80, catalogue.IconEar)
	// No supplier, no prices or service period yet: selectable, but Mark as Ordered refuses it.
	s.supplier = nil
	s.itemWith(catalogue.Params{Name: "Winter jacket", Details: "Insulated, waterproof", Active: true, DisplayRank: ptr(90),
		Icon: catalogue.IconJacket})
	// Inactive: hidden from Add Item, still in old snapshots.
	s.supplier = clothing
	s.itemWith(catalogue.Params{Name: "Rain coat", Details: "Discontinued model",
		AccountingPriceCents: ptr[int64](2500), ServicePeriodMonths: ptr(24), Active: false, DisplayRank: ptr(100), Icon: catalogue.IconJacket})

	starter := s.set("Warehouse starter kit", "Everything a new warehouse worker needs",
		shoes, 1, jacket, 1, trousers, 2, gloves, 10, helmet, 1)
	visitor := s.set("Visitor PPE", "Short-term site access",
		vest, 1, glasses, 1, helmet, 1)

	jonas := s.employee("Jonas", "Petraitis", "W-001", 184, 58, "43", "", "lt")
	ona := s.employee("Ona", "Kazlauskienė", "W-002", 165, 46, "39", "", "")
	tomas := s.employee("Tomas", "Jankauskas", "W-003", 190, 0, "45", "", "")
	rasa := s.employee("Rasa", "Stankevičiūtė", "W-004", 171, 50, "", "", "")
	mindaugas := s.employee("Mindaugas", "Vasiliauskas", "", 178, 54, "44", "", "")
	s.employer = &other.ID
	aleksandr := s.employee("Aleksandr", "Ivanov", "W-006", 189, 62, "46", "Prefers Russian", "ru")
	// A candidate, who may be employed later, and a former employee.
	s.employer = nil
	s.employee("Lukas", "Kandidatas", "", 180, 52, "44", "Interview in December", "lt")
	s.employer = &home.ID
	former := s.employee("Inga", "Buvusi", "W-007", 168, 44, "39", "", "")
	if s.err == nil && len(former.Employments) > 0 {
		_, err := employees.EndEmployment(ctx, former.ID, former.Employments[0].ID, clock.now().In(loc).AddDate(0, 0, 30).Format(time.DateOnly),
			systemPrincipal, admin.ID)
		s.fail("former employee", err)
	}
	if s.err != nil {
		return s.err
	}

	// Orders, oldest first so record numbers follow the dates.
	var given []uuid.UUID // orders given, whose records the vault archives
	clock.daysAgo(start, loc, 120)
	o := s.orderSet(jonas, starter)
	clock.daysAgo(start, loc, 115)
	s.givePaper(o)
	given = append(given, o)

	clock.daysAgo(start, loc, 60)
	o = s.orderLines(ona, shoes, 1, gloves, 10)
	clock.daysAgo(start, loc, 57)
	s.givePaper(o)
	given = append(given, o)

	clock.daysAgo(start, loc, 30)
	o = s.orderLines(mindaugas, jacket, 1, trousers, 2)
	clock.daysAgo(start, loc, 28)
	s.giveElectronic(o)
	given = append(given, o)

	clock.daysAgo(start, loc, 10)
	s.orderLines(aleksandr, jacket, 1, trousers, 2, shoes, 1)

	clock.daysAgo(start, loc, 2)
	s.orderSet(tomas, visitor)

	clock.daysAgo(start, loc, 1)
	s.orderLines(jonas, gloves, 10)
	if s.err != nil {
		return s.err
	}

	// Company Assets: SIM cards in each status and equipment, one record per
	// item, given on paper forms (furniture without one), one card returned and
	// then blocked, one not returned.
	clock.daysAgo(start, loc, 100)
	prefs := settings.NewService(settings.NewPostgresRepository(pool), settings.WithClock(clock.now))
	if _, err := prefs.UpdateSIMProviders(ctx, settings.SIMProvidersParams{Providers: []settings.SIMProvider{
		{Name: "Telia", Email: "verslas@telia.lt", DefaultPlan: "Biz 10 GB"},
		{Name: "Bitė", Email: "verslas@bite.lt", DefaultPlan: "Verslas 20 GB"},
		{Name: "Tele2"},
	}, Default: "Telia"}, admin.ID); err != nil {
		return fmt.Errorf("SIM providers: %w", err)
	}
	sim1 := s.sim("SIM-000001", "8937 0011 2233 4455 667", "+370 612 40118", "Telia", "Biz 10 GB", asset.StatusActive)
	sim2 := s.sim("SIM-000002", "8937 0011 2233 4455 668", "+370 612 40119", "Telia", "Biz 10 GB", asset.StatusActive)
	sim3 := s.sim("SIM-000003", "8937 0102 7788 1200 015", "+370 655 21987", "Bitė", "Verslas 20 GB", asset.StatusActive)
	sim4 := s.sim("SIM-000004", "8937 0102 7788 1200 016", "+370 655 21988", "Bitė", "Verslas 20 GB", asset.StatusActive)
	s.sim("SIM-000005", "8937 0011 2233 4455 669", "+370 612 40120", "Telia", "Biz 10 GB", asset.StatusActive)
	// Made-up PIN and PUK, as on a card's carrier, so Show PIN and PUK has something to show (the guide's shot).
	s.simCodes(sim3, "4826", "31597264")
	laptop := s.equipment("PC-000001", "Laptop Dell Latitude 5440", asset.CategoryComputer, "5CD3421K7Q", 90000)
	s.equipment("PC-000002", "Laptop Dell Latitude 5440", asset.CategoryComputer, "5CD3421K9T", 90000)
	phone := s.equipment("PH-000001", "Samsung Galaxy A55", asset.CategoryPhone, "R58X12AB34C", 35000)
	s.equipment("DRV-000001", "Backup drive 2 TB", asset.CategoryExternalDrive, "WX12A3456789", 9000)
	chair := s.equipment("FUR-000001", "Office chair", asset.CategoryFurniture, "", 0)
	s.equipment("FUR-000002", "Standing desk", asset.CategoryFurniture, "", 0)

	clock.daysAgo(start, loc, 95)
	jonasSIM := s.give(sim1, jonas)
	s.give(laptop, jonas)
	// The signed form scanned the next day; the laptop's is still missing.
	clock.daysAgo(start, loc, 94)
	if store != nil {
		s.signedCopy(sim1, jonasSIM, "SIM-000001 Jonas Petraitis signed.pdf")
	}
	clock.daysAgo(start, loc, 90)
	tomasSIM := s.give(sim4, tomas)
	clock.daysAgo(start, loc, 60)
	mindaugasSIM := s.give(sim3, mindaugas)
	clock.daysAgo(start, loc, 45)
	s.give(chair, ona)
	clock.daysAgo(start, loc, 30)
	aleksandrSIM := s.give(sim2, aleksandr)
	s.give(phone, aleksandr)
	clock.daysAgo(start, loc, 25)
	s.giveBack(sim4)
	clock.daysAgo(start, loc, 24)
	s.status(sim4, asset.StatusBlocked)
	clock.daysAgo(start, loc, 3)
	s.notReturned(sim3, "Left without notice")
	clock.daysAgo(start, loc, 2)
	s.sim("SIM-000006", "8937 0203 5544 0099 001", "", "Tele2", "", asset.StatusNotActivated)
	if s.err != nil {
		return s.err
	}

	// Document Vault: the SIM cards' forms and the given orders' records
	// archived, as the worker does after each; documents uploaded over the
	// months, one certificate expiring soon; an employment contract template.
	if store != nil {
		clock.daysAgo(start, loc, 20)
		for _, id := range []uuid.UUID{jonasSIM, tomasSIM, mindaugasSIM, aleksandrSIM} {
			s.fail("archive form", vaultDocs.Archive(ctx, vault.SourceAssignment, id))
		}
		for _, id := range given {
			s.fail("archive record", vaultDocs.Archive(ctx, vault.SourceOrder, id))
		}
		uploader := vaultdoc.Reader{Kind: kit.PrincipalUser, ID: admin.ID, UserID: admin.ID, Tenant: kit.DefaultTenant, Caps: kit.CapsFull,
			Actions: []kit.Action{vault.PermRead, vault.PermManage, kit.Action(role.SIMCardsRead)}}
		day := func(n int) *string { d := clock.now().In(loc).AddDate(0, 0, n).Format(time.DateOnly); return &d }
		upload := func(typeKey, title, file string, date, until *string, links ...vaultdoc.LinkRef) {
			if s.err != nil {
				return
			}
			_, err := vaultDocs.Upload(ctx, uploader, typeKey, vaultdoc.Details{Title: title, DocumentDate: date, ValidUntil: until, Links: links},
				vaultdoc.Upload{FileName: file, Data: onePagePDF(title)})
			s.fail("document "+title, err)
		}
		clock.daysAgo(start, loc, 140)
		upload("employee.certificate", "Pirmoji pagalba", "Pirmoji_pagalba_Kazlauskiene.pdf", day(0), day(160),
			vaultdoc.LinkRef{Kind: vault.Employee, ID: ona.ID})
		clock.daysAgo(start, loc, 110)
		upload("employee.training", "Darbų saugos instruktažas", "Instruktazas_Petraitis.pdf", day(0), day(365),
			vaultdoc.LinkRef{Kind: vault.Employee, ID: jonas.ID})
		clock.daysAgo(start, loc, 98)
		upload("asset.document", "Telia Biz 10 GB sutartis", "Telia_sutartis.pdf", day(0), nil,
			vaultdoc.LinkRef{Kind: vault.Asset, ID: sim1.ID})
		clock.daysAgo(start, loc, 64)
		upload("invoice", "Sąskaita DR-2026-0412", "DR-2026-0412.pdf", day(0), nil,
			vaultdoc.LinkRef{Kind: vault.Supplier, ID: *clothing}, vaultdoc.LinkRef{Kind: vault.Company, ID: home.ID})
		clock.daysAgo(start, loc, 12)
		upload("employee.certificate", "Darbas aukštyje", "Darbas_aukstyje_Jankauskas.pdf", day(-700), day(28),
			vaultdoc.LinkRef{Kind: vault.Employee, ID: tomas.ID})
		upload("invoice", "Sąskaita AP-2026-0087", "AP-2026-0087.pdf", day(0), nil,
			vaultdoc.LinkRef{Kind: vault.Supplier, ID: *safety}, vaultdoc.LinkRef{Kind: vault.Company, ID: home.ID})
		if s.err != nil {
			return s.err
		}
		clock.daysAgo(start, loc, 7)
		if err := seedContractTemplate(ctx, templates, admin.ID); err != nil {
			return fmt.Errorf("document template: %w", err)
		}
	}

	logger.Info("demo data seeded",
		slog.Int("catalogue_items", 10), slog.Int("item_sets", 2), slog.Int("employees", 6), slog.Int("orders", s.ordered),
		slog.Int("assets", s.assetCount),
		slog.String("without_shoe_size", rasa.FirstName+" "+rasa.LastName))
	return nil
}

// seedContractTemplate adds and publishes an employment contract's template,
// with the employer's and employee's details, two asked fields and the
// signatures.
func seedContractTemplate(ctx context.Context, templates *vaulttemplate.Service, actor uuid.UUID) error {
	type R = vaulttemplate.Run
	text := func(t string) R { return R{Text: t} }
	field := func(k string) R { return R{Field: k} }
	tpl, err := templates.Create(ctx, vaulttemplate.Details{Type: "employment.contract", Name: "Darbo sutartis, neterminuota", Language: "lt"}, actor)
	if err != nil {
		return err
	}
	body := vaulttemplate.Body{Format: vaulttemplate.Format, Blocks: []vaulttemplate.Block{
		{Type: vaulttemplate.Heading, Level: 1, Text: []R{text("DARBO SUTARTIS Nr. "), field("document.number")}},
		{Type: vaulttemplate.Paragraph, Text: []R{field("document.date"), text(", Vilnius")}},
		{Type: vaulttemplate.Fields, Pairs: []vaulttemplate.Pair{
			{Label: []R{text("Darbdavys")}, Value: []R{field("company.name"), text(", įmonės kodas "), field("company.code")}},
			{Label: []R{text("Darbuotojas")}, Value: []R{field("employee.name")}},
			{Label: []R{text("Pareigos")}, Value: []R{field("input.position")}},
			{Label: []R{text("Darbo užmokestis")}, Value: []R{field("input.salary"), text(" per mėnesį")}},
			{Label: []R{text("Darbo pradžia")}, Value: []R{field("employment.from")}},
		}},
		{Type: vaulttemplate.Heading, Level: 2, Text: []R{text("Sutarties sąlygos")}},
		{Type: vaulttemplate.List, Ordered: true, Items: [][]R{
			{text("Darbuotojas dirba visą darbo laiką, 40 valandų per savaitę.")},
			{text("Darbo užmokestis mokamas du kartus per mėnesį.")},
			{text("Sutartis neterminuota; ją nutraukti galima Darbo kodekso nustatyta tvarka.")},
		}},
		{Type: vaulttemplate.Signatures, Signatures: []vaulttemplate.Signature{
			{Label: []R{text("Darbdavys")}, Under: []R{field("user.name")}},
			{Label: []R{text("Darbuotojas")}, Under: []R{field("employee.name")}},
		}},
	}}
	asked := []vaulttemplate.Asked{
		{Key: "position", Label: "Pareigos", Kind: vaulttemplate.AskText, Required: true},
		{Key: "salary", Label: "Darbo užmokestis", Kind: vaulttemplate.AskMoney, Required: true},
	}
	if _, err := templates.SaveDraft(ctx, tpl.ID, body, asked, actor); err != nil {
		return err
	}
	_, err = templates.Publish(ctx, tpl.ID, actor)
	return err
}

// seeder makes each call as the admin and keeps the first error, so the
// script reads as a list of data rather than of error checks.
type seeder struct {
	ctx   context.Context
	actor uuid.UUID
	// employer is the company the next employees are employed by, from the
	// clock's day; nil adds candidates.
	employer  *uuid.UUID
	suppliers *supplier.Service
	// supplier is the one the next items name; nil for none.
	supplier   *uuid.UUID
	items      *catalogue.Service
	employees  *employee.Service
	sets       *itemset.Service
	orders     *order.Service
	assets     *asset.Service
	today      func() string // the clock's day in the organisation's timezone
	ordered    int
	assetCount int
	err        error
}

func (s *seeder) fail(what string, err error) {
	if err != nil && s.err == nil {
		s.err = fmt.Errorf("seed %s: %w", what, err)
	}
}

func (s *seeder) item(name, details string, purchase *int64, cents int64, months, rank int, icon catalogue.Icon) uuid.UUID {
	return s.itemWith(catalogue.Params{Name: name, Details: details, PurchasePriceCents: purchase,
		AccountingPriceCents: &cents, ServicePeriodMonths: &months, Active: true, DisplayRank: &rank, Icon: icon})
}

func (s *seeder) itemWith(p catalogue.Params) uuid.UUID {
	if s.err != nil {
		return uuid.Nil
	}
	if p.SupplierID == nil {
		p.SupplierID = s.supplier
	}
	it, err := s.items.Create(s.ctx, p, systemPrincipal, s.actor)
	s.fail("catalogue item "+p.Name, err)
	return it.ID
}

// supplierOf adds a supplier and returns its id; nil after an earlier error.
func (s *seeder) supplierOf(p supplier.Params) *uuid.UUID {
	if s.err != nil {
		return nil
	}
	sup, err := s.suppliers.Create(s.ctx, p, s.actor)
	s.fail("supplier "+p.Name, err)
	return &sup.ID
}

// set takes item/quantity pairs.
func (s *seeder) set(name, description string, pairs ...any) uuid.UUID {
	if s.err != nil {
		return uuid.Nil
	}
	p := itemset.Params{Name: name, Description: description, Active: true}
	for i := 0; i < len(pairs); i += 2 {
		p.Lines = append(p.Lines, itemset.LineParams{CatalogueItemID: pairs[i].(uuid.UUID), DefaultQuantity: pairs[i+1].(int)})
	}
	set, err := s.sets.Create(s.ctx, p, s.actor)
	s.fail("item set "+name, err)
	return set.ID
}

// employee adds an employee, employed by s.employer from the clock's day (a
// candidate without one); a clothing size of 0, an empty shoe size and an
// empty language are not recorded.
func (s *seeder) employee(first, last, code string, heightCm, clothing int, shoe, notes, lang string) employee.Employee {
	if s.err != nil {
		return employee.Employee{}
	}
	p := employee.Params{
		FirstName: first, LastName: last, Code: optional(code), HeightCm: &heightCm,
		ClothingSize: optionalInt(clothing), ShoeSize: optional(shoe), Notes: notes, PreferredLanguage: optional(lang),
	}
	if s.employer != nil {
		p.Employment = &employee.EmployParams{CompanyID: *s.employer, StartedOn: optional(s.today())}
	}
	e, err := s.employees.Create(s.ctx, p, systemPrincipal, s.actor)
	s.fail("employee "+first+" "+last, err)
	return e
}

// orderSet applies an item set as Create Order does and marks it as ordered.
func (s *seeder) orderSet(e employee.Employee, setID uuid.UUID) uuid.UUID {
	if s.err != nil {
		return uuid.Nil
	}
	res, err := s.orders.ApplyItemSet(s.ctx, setID, e.ID)
	s.fail("apply item set", err)
	return s.markAsOrdered(e, res)
}

// orderLines resolves item/quantity pairs as Create Order does and marks them
// as ordered.
func (s *seeder) orderLines(e employee.Employee, pairs ...any) uuid.UUID {
	if s.err != nil {
		return uuid.Nil
	}
	var lines []order.ResolveLine
	for i := 0; i < len(pairs); i += 2 {
		lines = append(lines, order.ResolveLine{CatalogueItemID: pairs[i].(uuid.UUID), Quantity: pairs[i+1].(int)})
	}
	res, err := s.orders.Resolve(s.ctx, e.ID, lines)
	s.fail("resolve order", err)
	return s.markAsOrdered(e, res)
}

// markAsOrdered takes the resolved sizes, including suggestions from height,
// as a user accepting the form would.
func (s *seeder) markAsOrdered(e employee.Employee, res order.Resolution) uuid.UUID {
	if s.err != nil {
		return uuid.Nil
	}
	p := order.MarkAsOrderedParams{EmployeeID: e.ID}
	for _, l := range res.Lines {
		if l.SizeMissing || l.PriceMissing || l.Unavailable {
			s.fail("order for "+e.FirstName, fmt.Errorf("line %s is not orderable", l.ItemName))
			return uuid.Nil
		}
		p.Lines = append(p.Lines, order.LineParams{CatalogueItemID: l.CatalogueItemID, Quantity: l.Quantity, Size: l.Size})
	}
	o, err := s.orders.MarkAsOrdered(s.ctx, p, s.actor)
	s.fail("mark as ordered for "+e.FirstName, err)
	if err == nil {
		s.ordered++
	}
	return o.ID
}

func (s *seeder) givePaper(orderID uuid.UUID) {
	if s.err != nil {
		return
	}
	_, err := s.orders.ConfirmPaper(s.ctx, orderID, s.actor)
	s.fail("paper confirmation", err)
}

// giveElectronic confirms through a link, as the employee would on the public
// page. The token is used here and never printed.
func (s *seeder) giveElectronic(orderID uuid.UUID) {
	if s.err != nil {
		return
	}
	token, _, err := s.orders.CreateConfirmationLink(s.ctx, orderID, s.actor)
	if err != nil {
		s.fail("confirmation link", err)
		return
	}
	_, err = s.orders.ConfirmByToken(s.ctx, token, true)
	s.fail("electronic confirmation", err)
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func optionalInt(n int) *int {
	if n == 0 {
		return nil
	}
	return &n
}

func ptr[T any](v T) *T { return &v }

// sim adds a SIM card; without a phone number it has no plan or value yet.
func (s *seeder) sim(number, simNo, phoneNo, provider, plan string, status asset.Status) asset.View {
	p := asset.Params{InventoryNo: number, SimNo: &simNo, Provider: &provider}
	if phoneNo != "" {
		p.PhoneNo, p.Plan, p.NonReturnValueCents = &phoneNo, &plan, ptr[int64](2500)
	}
	return s.addAsset(asset.CreateParams{Kind: asset.KindSIM, ConnectionStatus: &status, Params: p})
}

// equipment adds one item; furniture has no value, as it is given without a form.
func (s *seeder) equipment(number, name string, c asset.Category, serial string, valueCents int64) asset.View {
	p := asset.Params{InventoryNo: number, Name: &name, Category: &c, SerialNo: optional(serial)}
	if valueCents > 0 {
		p.NonReturnValueCents = &valueCents
	}
	return s.addAsset(asset.CreateParams{Kind: asset.KindEquipment, Params: p})
}

func (s *seeder) addAsset(p asset.CreateParams) asset.View {
	if s.err != nil {
		return asset.View{}
	}
	v, err := s.assets.Create(s.ctx, p, s.actor)
	s.fail("asset "+p.InventoryNo, err)
	s.assetCount++
	return v
}

// give gives the asset today, against its printed and signed form when it
// needs one, as Give does after Print Form.
func (s *seeder) give(a asset.View, e employee.Employee) uuid.UUID {
	if s.err != nil {
		return uuid.Nil
	}
	p := asset.GiveParams{FormParams: asset.FormParams{EmployeeID: e.ID, GivenDate: s.today()}}
	if a.NeedsForm {
		form, err := s.assets.Preview(s.ctx, a.ID, p.FormParams)
		if err != nil {
			s.fail("form for "+a.InventoryNo, err)
			return uuid.Nil
		}
		p.PaperFormSigned, p.FormHash = true, form.DocumentHash
	}
	given, err := s.assets.Give(s.ctx, a.ID, p, s.actor)
	s.fail("give "+a.InventoryNo, err)
	return given.ID
}

// signedCopy uploads a one-page PDF as the scan of the assignment's signed form.
func (s *seeder) signedCopy(a asset.View, assignmentID uuid.UUID, name string) {
	if s.err != nil {
		return
	}
	_, err := s.assets.UploadSignedCopy(s.ctx, a.ID, assignmentID, asset.Upload{FileName: name, Data: onePagePDF("Signed assignment form " + a.InventoryNo)}, s.actor)
	s.fail("signed copy of "+a.InventoryNo, err)
}

// onePagePDF is a valid one-page PDF showing text: a demo stand-in for a scan.
func onePagePDF(text string) []byte {
	stream := "BT /F1 18 Tf 72 720 Td (" + text + ") Tj ET"
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}
	var b strings.Builder
	b.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects))
	for i, o := range objects {
		offsets[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, off := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return []byte(b.String())
}

func (s *seeder) giveBack(a asset.View) {
	if s.err != nil {
		return
	}
	_, err := s.assets.Return(s.ctx, a.ID, asset.ReturnParams{}, s.actor)
	s.fail("return "+a.InventoryNo, err)
}

// simCodes keeps a SIM card's PIN and PUK, when the API has the key to seal them.
func (s *seeder) simCodes(a asset.View, pin, puk string) {
	if s.err != nil {
		return
	}
	err := s.assets.SetSIMCodes(s.ctx, a.ID, asset.SIMCodes{PIN: pin, PUK: puk}, s.actor)
	if errors.Is(err, asset.ErrSIMCodesUnavailable) {
		return
	}
	s.fail("PIN and PUK of "+a.InventoryNo, err)
}

func (s *seeder) status(a asset.View, st asset.Status) {
	if s.err != nil {
		return
	}
	_, err := s.assets.ChangeStatus(s.ctx, a.ID, string(st), s.actor)
	s.fail("status of "+a.InventoryNo, err)
}

func (s *seeder) notReturned(a asset.View, comment string) {
	if s.err != nil {
		return
	}
	_, err := s.assets.MarkNotReturned(s.ctx, a.ID, asset.NotReturnedParams{Whereabouts: string(asset.WhereaboutsUnknown), Comment: comment}, s.actor)
	s.fail("not returned "+a.InventoryNo, err)
}
