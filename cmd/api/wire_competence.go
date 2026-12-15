package main

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/ppe-next2/internal/competence/qualification"
	"github.com/remisb/ppe-next2/internal/competence/topology"
)

// The Competence context's wiring (ADR 0001, ADR 0011): its services over the
// pool. Its ports onto other contexts (a person's qualifications onto People)
// are answered here as they come (slice Q2).

// newTopology is the qualifications topology over pool.
func newTopology(pool *pgxpool.Pool) *topology.Service {
	return topology.NewService(topology.NewPostgresRepository(pool))
}

// newQualifications is people's qualifications over pool, checked against
// topologies' newest published version.
func newQualifications(pool *pgxpool.Pool, topologies *topology.Service) *qualification.Service {
	return qualification.NewService(qualification.NewPostgresRepository(pool), topologies)
}
