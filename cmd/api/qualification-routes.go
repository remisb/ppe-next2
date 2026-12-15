package main

import (
	"net/http"
	"strconv"

	"github.com/remisb/ppe-next2/internal/competence/qualification"
	"github.com/remisb/ppe-next2/internal/competence/topology"
	"github.com/remisb/ppe-next2/internal/domain/role"
)

type topologyHandler struct{ topology *topology.Service }

type qualificationHandler struct{ cards *qualification.Service }

// registerQualificationRoutes mounts the qualifications topology's reads (ADR
// 0011, docs/specs/qualification-topology-service.md): the newest published
// version, which the staff app builds a person's card from, for whoever sees
// qualifications or the topology; every version, for the topology's readers.
//
// A person's qualifications (WARE-77, docs/specs/qualification-service.md): their
// card with what the newest version finds in it, and Edit Qualifications…'s save.
func registerQualificationRoutes(rt *router, topo *topology.Service, cards *qualification.Service) {
	h := &topologyHandler{topology: topo}
	rt.restrictedAny("GET /api/v1/qualifications/topology", h.latest, role.QualificationsRead, role.TopologyRead)
	rt.restricted("GET /api/v1/qualifications/topology/versions", h.versions, role.TopologyRead)
	rt.restricted("GET /api/v1/qualifications/topology/versions/{n}", h.version, role.TopologyRead)
	q := &qualificationHandler{cards: cards}
	rt.restricted("GET /api/v1/qualifications/employees", q.list, role.QualificationsRead)
	rt.restricted("GET /api/v1/qualifications/employees/{id}", q.get, role.QualificationsRead)
	rt.restricted("PUT /api/v1/qualifications/employees/{id}", q.save, role.QualificationsManage)
}

// list is every live person's held tags: the Employees list's compact line and filters (WARE-78).
func (h *qualificationHandler) list(w http.ResponseWriter, r *http.Request) {
	list, err := h.cards.List(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *qualificationHandler) get(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDPath(r, "id")
	if err != nil {
		writeError(w, r, err)
		return
	}
	v, err := h.cards.Get(r.Context(), id)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// saveQualifications is Edit Qualifications…'s body: every choice the card holds.
type saveQualifications struct {
	Holdings []topology.Holding `json:"holdings"`
}

func (h *qualificationHandler) save(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDPath(r, "id")
	if err != nil {
		writeError(w, r, err)
		return
	}
	actor, req, ok := withBody[saveQualifications](w, r)
	if !ok {
		return
	}
	v, err := h.cards.Save(r.Context(), id, req.Holdings, actor)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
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
