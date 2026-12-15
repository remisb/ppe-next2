package main

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/ppe-next2/internal/competence/qualification"
	"github.com/remisb/ppe-next2/internal/competence/topology"
)

// The Competence context's wiring (ADR 0001, ADR 0011): its services over the
// pool. Its ports onto other contexts (a person's qualifications onto People)
// are answered here as they come (slice Q2).

// newCompetence is the qualifications topology and people's qualifications
// over pool: a person's card is checked against the newest published
// version, and a draft's effects are counted on everyone's cards
// (topology.People, which the topology may not import).
func newCompetence(pool *pgxpool.Pool) (*topology.Service, *qualification.Service) {
	var cards *qualification.Service
	topo := topology.NewService(topology.NewPostgresRepository(pool), topology.WithPeople(peopleCards(func(ctx context.Context) ([]qualification.Holdings, error) {
		return cards.List(ctx)
	})))
	cards = qualification.NewService(qualification.NewPostgresRepository(pool), topo)
	return topo, cards
}

// peopleCards answers topology.People from the qualification module's list.
type peopleCards func(ctx context.Context) ([]qualification.Holdings, error)

func (p peopleCards) Holdings(ctx context.Context) ([][]topology.Holding, error) {
	list, err := p(ctx)
	if err != nil {
		return nil, err
	}
	out := make([][]topology.Holding, len(list))
	for i, h := range list {
		out[i] = h.Holdings
	}
	return out, nil
}
