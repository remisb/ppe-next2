package asset

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"github.com/remisb/foundation/kit"
)

// The actions on assets, one pair per kind (the catalogue's in internal/domain/role;
// cmd/api's TestDomainActionsAreTheCatalogues keeps them equal). Seeing
// Equipment & Furniture, and who holds each item, takes asset.equipment.read
// (the Equipment Assignments role). There is no "write implies read": who
// may change a kind sees its items only with its read action too, so every
// change checks read first (Changeable, MaySee then MayChange).
const (
	ActionSIMRead        kit.Action = "asset.sim.read"
	ActionSIMWrite       kit.Action = "asset.sim.write"
	ActionEquipmentRead  kit.Action = "asset.equipment.read"
	ActionEquipmentWrite kit.Action = "asset.equipment.write"
)

// resource is an asset of kind k as the Authorizer sees it.
func resource(k Kind) kit.Resource {
	if k == KindSIM {
		return kit.Resource{Type: "asset.sim"}
	}
	return kit.Resource{Type: "asset.equipment"}
}

// sees reports whether who may see assets of kind k. A kind that does not
// exist is left to validation.
func (s *Service) sees(ctx context.Context, who kit.Principal, k Kind) bool {
	switch k {
	case KindSIM:
		return s.authz.Can(ctx, who, ActionSIMRead, resource(k))
	case KindEquipment:
		return s.authz.Can(ctx, who, ActionEquipmentRead, resource(k))
	}
	return true
}

// seenKinds are the kinds who may see, each by the Authorizer's Filter (the
// whole tenant or nothing: every grant is on the tenant root).
func (s *Service) seenKinds(ctx context.Context, who kit.Principal) []Kind {
	return slices.DeleteFunc([]Kind{KindSIM, KindEquipment}, func(k Kind) bool {
		read := ActionEquipmentRead
		if k == KindSIM {
			read = ActionSIMRead
		}
		w, err := s.authz.Filter(ctx, who, read, resource(k).Type)
		return err != nil || !w.All()
	})
}

// MaySee is ErrNotPermitted (Equipment & Furniture) or ErrSIMsNotPermitted
// when who asks for a kind they may not see: the register, its tiles or Add
// Asset.
func (s *Service) MaySee(ctx context.Context, who kit.Principal, k Kind) error {
	switch {
	case s.sees(ctx, who, k):
		return nil
	case k == KindSIM:
		return ErrSIMsNotPermitted
	default:
		return ErrNotPermitted
	}
}

// MayChange is ErrMayNotChange when who may not change assets of kind k. A
// kind that does not exist is left to validation. It does not ask whether who
// sees the kind: a caller changing an item checks that first.
func (s *Service) MayChange(ctx context.Context, who kit.Principal, k Kind) error {
	write := ActionEquipmentWrite
	switch k {
	case KindSIM:
		write = ActionSIMWrite
	case KindEquipment:
	default:
		return nil
	}
	if !s.authz.Can(ctx, who, write, resource(k)) {
		return ErrMayNotChange
	}
	return nil
}

// Seen is ErrNotFound for an asset who may not see, as for one that does not
// exist, so its number and holder stay hidden. Every route on one asset checks
// it first; an asset's kind never changes.
func (s *Service) Seen(ctx context.Context, id uuid.UUID, who kit.Principal) error {
	_, err := s.seenKind(ctx, id, who)
	return err
}

// seenKind is the kind of live asset id when who may see it, else
// ErrNotFound.
func (s *Service) seenKind(ctx context.Context, id uuid.UUID, who kit.Principal) (Kind, error) {
	r, err := s.repo.Get(ctx, id)
	if err != nil {
		return "", err
	}
	if !s.sees(ctx, who, r.Asset.Kind) {
		return "", ErrNotFound
	}
	return r.Asset.Kind, nil
}

// Changeable is ErrNotFound for an asset who may not see, and ErrMayNotChange
// for one they see but may not change. Every write on one asset checks it
// first.
func (s *Service) Changeable(ctx context.Context, id uuid.UUID, who kit.Principal) error {
	k, err := s.seenKind(ctx, id, who)
	if err != nil {
		return err
	}
	return s.MayChange(ctx, who, k)
}
