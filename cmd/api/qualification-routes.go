package main

import (
	"net/http"
	"strconv"

	"github.com/remisb/ppe-next2/internal/competence/topology"
	"github.com/remisb/ppe-next2/internal/domain/role"
)

type topologyHandler struct{ topology *topology.Service }

// registerQualificationRoutes mounts the qualifications topology's reads (ADR
// 0011, docs/specs/qualification-topology-service.md): the newest published
// version, which the staff app builds a person's card from, for whoever sees
// qualifications or the topology; every version, for the topology's readers.
func registerQualificationRoutes(rt *router, topo *topology.Service) {
	h := &topologyHandler{topology: topo}
	rt.restrictedAny("GET /api/v1/qualifications/topology", h.latest, role.QualificationsRead, role.TopologyRead)
	rt.restricted("GET /api/v1/qualifications/topology/versions", h.versions, role.TopologyRead)
	rt.restricted("GET /api/v1/qualifications/topology/versions/{n}", h.version, role.TopologyRead)
}

func (h *topologyHandler) latest(w http.ResponseWriter, r *http.Request) {
	v, err := h.topology.Latest(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (h *topologyHandler) versions(w http.ResponseWriter, r *http.Request) {
	list, err := h.topology.Versions(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *topologyHandler) version(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil {
		writeError(w, r, topology.ErrNotFound)
		return
	}
	v, err := h.topology.Version(r.Context(), n)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}
