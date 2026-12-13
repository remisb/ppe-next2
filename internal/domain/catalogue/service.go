package catalogue

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/remisb/foundation/kit"

	"github.com/remisb/ppe-next2/internal/audit"
	"github.com/remisb/ppe-next2/internal/domain/size"
	"github.com/remisb/ppe-next2/internal/platform/authz"
)

// The catalogue's audit events (docs/specs/catalogue-service.md, "Audit").
const (
	// EventCreated: a new item; its after is the item's prices and service
	// period.
	EventCreated = "catalogue.created"
	// EventUpdated: the changed name, details, picture (with the size group it
	// brings) or display rank, before and after.
	EventUpdated = "catalogue.updated"
	// EventPriceChanged: either price, the currency or the service period
	// changed; before and after hold all four.
	EventPriceChanged = "catalogue.price_changed"
	// EventActivated: Activate, or an edit making the item active.
	EventActivated = "catalogue.activated"
	// EventDeactivated: Deactivate, or an edit making the item inactive.
	EventDeactivated = "catalogue.deactivated"
	// EventDeleted: a soft delete.
	EventDeleted = "catalogue.deleted"
	auditEntity  = "catalogue_item"

	// EventPictureChanged is a picture's new size group.
	EventPictureChanged = "catalogue.picture_changed"
	// PictureEntity is the audit entity type of a picture, keyed by its ID.
	PictureEntity = "catalogue_picture"
)

// Suppliers is what the catalogue needs from the suppliers
// (internal/domain/supplier): a live supplier's name and internal code.
type Suppliers interface {
	// Supplier is the live supplier's name and internal code; ok is false
	// when there is no live supplier with id.
	Supplier(ctx context.Context, id uuid.UUID) (sup SupplierRef, ok bool, err error)
}

// Service holds the Item Catalogue's use cases.
type Service struct {
	repo      Repository
	suppliers Suppliers
	now       func() time.Time
	newID     func() uuid.UUID
	// authz answers who may change prices (checkPrices).
	authz kit.Authorizer
}

// Option configures a Service.
type Option func(*Service)

// WithClock replaces the clock (UTC, microseconds, as Postgres stores them).
func WithClock(now func() time.Time) Option { return func(s *Service) { s.now = now } }

// SupplierRef is what an item shows of its supplier: its name and internal code.
type SupplierRef struct {
	Name string
	Code string
}

// WithSuppliers checks an item's supplier against the suppliers and names it
// in the item's events. Without it the database's foreign key alone refuses
// an unknown supplier, and events record no supplier's name.
func WithSuppliers(sup Suppliers) Option { return func(s *Service) { s.suppliers = sup } }

// WithAuthorizer sets what answers who may change prices; by default one
// answering from the principal's actions alone.
func WithAuthorizer(a kit.Authorizer) Option { return func(s *Service) { s.authz = a } }

// NewService is the catalogue service over repo.
func NewService(repo Repository, opts ...Option) *Service {
	s := &Service{repo: repo, now: func() time.Time { return time.Now().UTC().Truncate(time.Microsecond) }, newID: uuid.New, authz: authz.New(authz.Config{})}
	for _, o := range opts {
		o(s)
	}
	return s
}

// priceSnapshot is what price events record. Events written before migration
// 0021 hold the accounting price as unit_price_cents and no purchase price;
// readers fall back to that key, since audit events are never rewritten.
type priceSnapshot struct {
	PurchasePriceCents   *int64 `json:"purchase_price_cents"`
	AccountingPriceCents *int64 `json:"accounting_price_cents"`
	Currency             string `json:"currency"`
	ServicePeriodMonths  *int   `json:"service_period_months"`
}

// priceOf is i's prices and service period as price events record them.
func priceOf(i Item) priceSnapshot {
	return priceSnapshot{PurchasePriceCents: i.PurchasePriceCents, AccountingPriceCents: i.AccountingPriceCents,
		Currency: i.Currency, ServicePeriodMonths: i.ServicePeriodMonths}
}

// equal reports whether a and b hold the same values.
func (a priceSnapshot) equal(b priceSnapshot) bool {
	return eqPtr(a.PurchasePriceCents, b.PurchasePriceCents) && eqPtr(a.AccountingPriceCents, b.AccountingPriceCents) &&
		a.Currency == b.Currency && eqPtr(a.ServicePeriodMonths, b.ServicePeriodMonths)
}

// eqPtr reports whether a and b are both nil or point to equal values.
func eqPtr[T comparable](a, b *T) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

// event is an audit event on the item id by actor.
func (s *Service) event(actor uuid.UUID, name string, id uuid.UUID, at time.Time, before, after any) (*audit.Event, error) {
	return s.eventOn(auditEntity, actor, name, id, at, before, after)
}

// eventOn is an audit event on entity id by actor.
func (s *Service) eventOn(entity string, actor uuid.UUID, name string, id uuid.UUID, at time.Time, before, after any) (*audit.Event, error) {
	ev, err := audit.New(s.newID(), &actor, name, entity, id, at, before, after)
	if err != nil {
		return nil, err
	}
	return &ev, nil
}

// ActionPricesWrite changes an item's price and purchase price (the
// catalogue's in internal/domain/role; TestDomainActionsAreTheCatalogues in
// cmd/api keeps them equal). Without it they stay as they are, and a new item
// has none.
const ActionPricesWrite kit.Action = "catalogue.item_price.write"

// checkPrices is ErrNotPermitted when next's prices differ from cur's and
// who may not change them, as the Authorizer answers it. Any denial is 403:
// who sees the item may see its prices, there is no price read to fall back on.
func (s *Service) checkPrices(ctx context.Context, who kit.Principal, cur, next Item) error {
	if eqPtr(cur.PurchasePriceCents, next.PurchasePriceCents) && eqPtr(cur.AccountingPriceCents, next.AccountingPriceCents) {
		return nil
	}
	if s.authz.Can(ctx, who, ActionPricesWrite, kit.Resource{Type: "catalogue.item_price"}) {
		return nil
	}
	return ErrNotPermitted
}

// Create is Add Item: a new item, always in EUR, with catalogue.created. A
// price or purchase price needs catalogue.item_price.write (ErrNotPermitted).
func (s *Service) Create(ctx context.Context, p Params, who kit.Principal, actor uuid.UUID) (Item, error) {
	if actor == uuid.Nil {
		return Item{}, fieldError("actor", "is required")
	}
	if err := p.Validate(); err != nil {
		return Item{}, err
	}
	if err := s.checkPrices(ctx, who, Item{}, Item{PurchasePriceCents: p.PurchasePriceCents, AccountingPriceCents: p.AccountingPriceCents}); err != nil {
		return Item{}, err
	}
	sup, err := s.supplier(ctx, p.SupplierID)
	if err != nil {
		return Item{}, err
	}
	now := s.now()
	i := Item{
		ID: s.newID(), Name: p.Name, Details: p.Details,
		PurchasePriceCents: p.PurchasePriceCents, AccountingPriceCents: p.AccountingPriceCents,
		Currency: CurrencyEUR, ServicePeriodMonths: p.ServicePeriodMonths,
		Active: p.Active, DisplayRank: *p.DisplayRank, Icon: p.Icon,
		SupplierID: p.SupplierID, SupplierName: sup.name(), SupplierCode: sup.code(),
		CreatedAt: now, UpdatedAt: now, CreatedByUserID: actor, UpdatedByUserID: actor,
	}
	ev, err := s.event(actor, EventCreated, i.ID, now, nil, priceOf(i))
	if err != nil {
		return Item{}, err
	}
	return s.repo.Create(ctx, i, ev)
}

// Get is the live item, or ErrNotFound.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (Item, error) { return s.repo.Get(ctx, id) }

// List is every live item, active or not, in display order: the Item
// Catalogue.
func (s *Service) List(ctx context.Context) ([]Item, error) { return s.repo.List(ctx) }

// ListActive feeds the Add Item selector: inactive items never appear there,
// though they stay visible in order snapshots.
func (s *Service) ListActive(ctx context.Context) ([]Item, error) { return s.repo.ListActive(ctx) }

// Update replaces every mutable field. A change to either price or the service
// period records catalogue.price_changed with the before and after values; an
// active-flag change records activated/deactivated; a change to the name,
// details, picture or order records catalogue.updated, a new picture with the
// size group it brings. A price change needs catalogue.item_price.write.
func (s *Service) Update(ctx context.Context, id uuid.UUID, p Params, who kit.Principal, actor uuid.UUID) (Item, error) {
	if actor == uuid.Nil {
		return Item{}, fieldError("actor", "is required")
	}
	if err := p.Validate(); err != nil {
		return Item{}, err
	}
	groups, err := s.sizeGroups(ctx)
	if err != nil {
		return Item{}, err
	}
	sup, err := s.supplier(ctx, p.SupplierID)
	if err != nil {
		return Item{}, err
	}
	return s.repo.Update(ctx, id, func(cur Item) (Item, []audit.Event, error) {
		next := cur
		next.Name, next.Details = p.Name, p.Details
		if !eqPtr(cur.SupplierID, p.SupplierID) {
			next.SupplierID, next.SupplierName, next.SupplierCode = p.SupplierID, sup.name(), sup.code()
		}
		if p.Icon != cur.Icon {
			next.SizeGroup = groups[p.Icon]
		}
		next.PurchasePriceCents, next.AccountingPriceCents = p.PurchasePriceCents, p.AccountingPriceCents
		next.ServicePeriodMonths = p.ServicePeriodMonths
		next.Active, next.DisplayRank, next.Icon = p.Active, *p.DisplayRank, p.Icon
		if err := s.checkPrices(ctx, who, cur, next); err != nil {
			return Item{}, nil, err
		}
		return s.touch(cur, next, actor)
	})
}

// SetActive is Activate / Deactivate; the state it already has records
// nothing.
func (s *Service) SetActive(ctx context.Context, id uuid.UUID, active bool, actor uuid.UUID) (Item, error) {
	if actor == uuid.Nil {
		return Item{}, fieldError("actor", "is required")
	}
	return s.repo.Update(ctx, id, func(cur Item) (Item, []audit.Event, error) {
		next := cur
		next.Active = active
		return s.touch(cur, next, actor)
	})
}

// supplier is the live supplier id, nil for no id; ErrInvalid when id names
// no live supplier. Without Suppliers it is nil, and the database refuses an
// unknown id.
func (s *Service) supplier(ctx context.Context, id *uuid.UUID) (*SupplierRef, error) {
	if id == nil || s.suppliers == nil {
		return nil, nil
	}
	sup, ok, err := s.suppliers.Supplier(ctx, *id)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fieldError("supplier_id", "is not a supplier")
	}
	return &sup, nil
}

// name is the supplier's name, nil for none.
func (r *SupplierRef) name() *string {
	if r == nil {
		return nil
	}
	return &r.Name
}

// code is the supplier's internal code, nil for none.
func (r *SupplierRef) code() *string {
	if r == nil {
		return nil
	}
	return &r.Code
}

// sizeGroups maps each picture to its size group.
func (s *Service) sizeGroups(ctx context.Context) (map[Icon]size.Group, error) {
	pics, err := s.repo.Pictures(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[Icon]size.Group, len(pics))
	for _, p := range pics {
		out[p.Icon] = p.SizeGroup
	}
	return out, nil
}

// detailsChange is what catalogue.updated records: the changed descriptive
// fields and supplier, before and after. The size group is the picture's, so it is
// recorded only beside a new picture that brings another one.
func detailsChange(cur, next Item) (before, after map[string]any) {
	before, after = map[string]any{}, map[string]any{}
	set := func(key string, changed bool, b, a any) {
		if changed {
			before[key], after[key] = b, a
		}
	}
	set("name", cur.Name != next.Name, cur.Name, next.Name)
	set("details", cur.Details != next.Details, cur.Details, next.Details)
	set("icon", cur.Icon != next.Icon, cur.Icon, next.Icon)
	set("size_group", cur.Icon != next.Icon && cur.SizeGroup != next.SizeGroup, cur.SizeGroup, next.SizeGroup)
	set("display_rank", cur.DisplayRank != next.DisplayRank, cur.DisplayRank, next.DisplayRank)
	// The supplier by its id and its name then, so the Audit log can name it.
	set("supplier_id", !eqPtr(cur.SupplierID, next.SupplierID), cur.SupplierID, next.SupplierID)
	set("supplier", !eqPtr(cur.SupplierID, next.SupplierID), cur.SupplierName, next.SupplierName)
	return before, after
}

// touch stamps next and builds an event for each kind of change: the prices
// (the item's price history), activation, and the descriptive fields.
func (s *Service) touch(cur, next Item, actor uuid.UUID) (Item, []audit.Event, error) {
	now := s.now()
	next.UpdatedAt, next.UpdatedByUserID = now, actor
	var evs []audit.Event
	add := func(name string, before, after any) error {
		ev, err := s.event(actor, name, cur.ID, now, before, after)
		if err == nil {
			evs = append(evs, *ev)
		}
		return err
	}
	if !priceOf(cur).equal(priceOf(next)) {
		if err := add(EventPriceChanged, priceOf(cur), priceOf(next)); err != nil {
			return next, nil, err
		}
	}
	if cur.Active != next.Active {
		name := EventDeactivated
		if next.Active {
			name = EventActivated
		}
		if err := add(name, nil, nil); err != nil {
			return next, nil, err
		}
	}
	if before, after := detailsChange(cur, next); len(after) > 0 {
		if err := add(EventUpdated, before, after); err != nil {
			return next, nil, err
		}
	}
	return next, evs, nil
}

// Delete soft-deletes an item with catalogue.deleted. Order snapshots keep
// its values; it leaves Add Item and the catalogue, and its name is free again.
func (s *Service) Delete(ctx context.Context, id uuid.UUID, actor uuid.UUID) error {
	if actor == uuid.Nil {
		return fieldError("actor", "is required")
	}
	_, err := s.repo.Update(ctx, id, func(cur Item) (Item, []audit.Event, error) {
		now := s.now()
		next := cur
		next.DeletedAt, next.DeletedByUserID = &now, &actor
		next.UpdatedAt, next.UpdatedByUserID = now, actor
		ev, err := s.event(actor, EventDeleted, cur.ID, now, nil, nil)
		if err != nil {
			return next, nil, err
		}
		return next, []audit.Event{*ev}, nil
	})
	return err
}

// PriceHistory is the live item's prices and service period over time, newest
// first: each change, then the values it was created with.
func (s *Service) PriceHistory(ctx context.Context, id uuid.UUID) ([]PriceEntry, error) {
	if _, err := s.repo.Get(ctx, id); err != nil {
		return nil, err
	}
	return s.repo.PriceHistory(ctx, id)
}

// Pictures lists every picture in Icons order, with the size group it gives
// its items and how many live items have it.
func (s *Service) Pictures(ctx context.Context) ([]Picture, error) { return s.repo.Pictures(ctx) }

// pictureChange is what catalogue.picture_changed records on each side; the
// icon names the picture on the Audit log.
type pictureChange struct {
	Icon      Icon       `json:"icon"`
	SizeGroup size.Group `json:"size_group"`
}

// UpdatePicture sets a picture's size group, and so every item's that has it.
// Saving the size group it already has records nothing.
func (s *Service) UpdatePicture(ctx context.Context, icon Icon, p PictureParams, actor uuid.UUID) (Picture, error) {
	if actor == uuid.Nil {
		return Picture{}, fieldError("actor", "is required")
	}
	icon = Icon(strings.ToLower(strings.TrimSpace(string(icon))))
	if !icon.Valid() {
		return Picture{}, ErrPictureNotFound
	}
	if err := p.Validate(); err != nil {
		return Picture{}, err
	}
	return s.repo.UpdatePicture(ctx, icon, func(cur Picture) (Picture, []audit.Event, error) {
		if cur.SizeGroup == p.SizeGroup {
			return cur, nil, nil
		}
		next := cur
		next.SizeGroup = p.SizeGroup
		ev, err := s.eventOn(PictureEntity, actor, EventPictureChanged, cur.ID, s.now(),
			pictureChange{cur.Icon, cur.SizeGroup}, pictureChange{next.Icon, next.SizeGroup})
		if err != nil {
			return next, nil, err
		}
		return next, []audit.Event{*ev}, nil
	})
}

// rankStep is the gap Move leaves between items when it numbers them again.
const rankStep = 10

// Move puts an item in front of another in the display order (Add Item's and
// the catalogue's), or last when before is nil. It changes as few display ranks
// as it can: only the moved item's, to one between its new neighbours', when
// there is room; else every item is numbered again 10, 20, 30… Each changed
// rank is a catalogue.updated event. It returns every live item in the new order.
func (s *Service) Move(ctx context.Context, id uuid.UUID, before *uuid.UUID, actor uuid.UUID) ([]Item, error) {
	if actor == uuid.Nil {
		return nil, fieldError("actor", "is required")
	}
	if before != nil && *before == id {
		return nil, fieldError("before_id", "must be another item")
	}
	return s.repo.Reorder(ctx, func(cur []Item) ([]Item, []audit.Event, error) {
		order := make([]Item, 0, len(cur))
		var moved *Item
		for _, i := range cur {
			if i.ID == id {
				moved = &i
				continue
			}
			order = append(order, i)
		}
		if moved == nil {
			return nil, nil, ErrNotFound
		}
		at := len(order)
		if before != nil {
			at = slices.IndexFunc(order, func(i Item) bool { return i.ID == *before })
			if at < 0 {
				return nil, nil, fieldError("before_id", "is not a live item")
			}
		}
		order = slices.Insert(order, at, *moved)
		var changed []Item
		var evs []audit.Event
		for n, rank := range newRanks(order, at) {
			if order[n].DisplayRank == rank {
				continue
			}
			next := order[n]
			next.DisplayRank = rank
			next, ev, err := s.touch(order[n], next, actor)
			if err != nil {
				return nil, nil, err
			}
			changed, evs = append(changed, next), append(evs, ev...)
		}
		return changed, evs, nil
	})
}

// newRanks gives the items of order, where the item at moved has just been put,
// their display ranks: theirs, with the moved item's between its neighbours'
// when they leave room, else 10, 20, 30… for all. The others keep their order,
// so only the moved item needs a rank strictly between its neighbours'.
func newRanks(order []Item, moved int) []int {
	out := make([]int, len(order))
	for n, i := range order {
		out[n] = i.DisplayRank
	}
	lo, hi := -1, -1 // the neighbours' ranks; -1 for none
	if moved > 0 {
		lo = order[moved-1].DisplayRank
	}
	if moved < len(order)-1 {
		hi = order[moved+1].DisplayRank
	}
	r := order[moved].DisplayRank
	switch {
	case (lo < 0 || lo < r) && (hi < 0 || r < hi):
		return out // already between them
	case hi < 0:
		out[moved] = lo + rankStep
		return out
	case lo < 0 && hi >= rankStep:
		out[moved] = hi - rankStep
		return out
	case lo < 0 && hi >= 1:
		out[moved] = hi / 2
		return out
	case lo >= 0 && hi-lo >= 2:
		out[moved] = lo + (hi-lo)/2
		return out
	}
	for n := range out {
		out[n] = (n + 1) * rankStep
	}
	return out
}
