package main

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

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
	// The one draft (slice Q5a, WARE-80): Edit draft, item by item, Publish, Discard draft.
	rt.restricted("GET /api/v1/qualifications/topology/draft", h.draft, role.TopologyManage)
	rt.restricted("POST /api/v1/qualifications/topology/draft", h.startDraft, role.TopologyManage)
	rt.restricted("DELETE /api/v1/qualifications/topology/draft", h.discard, role.TopologyManage)
	rt.restricted("PUT /api/v1/qualifications/topology/draft/groups/{code}", h.saveGroup, role.TopologyManage)
	rt.restricted("DELETE /api/v1/qualifications/topology/draft/groups/{code}", h.deleteGroup, role.TopologyManage)
	rt.restricted("PUT /api/v1/qualifications/topology/draft/tags/{code}", h.saveTag, role.TopologyManage)
	rt.restricted("DELETE /api/v1/qualifications/topology/draft/tags/{code}", h.deleteTag, role.TopologyManage)
	rt.restricted("POST /api/v1/qualifications/topology/draft/publish", h.publish, role.TopologyManage)
	rt.restricted("PUT /api/v1/qualifications/topology/draft/layout", h.saveLayout, role.TopologyManage)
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

func (h *topologyHandler) draft(w http.ResponseWriter, r *http.Request) {
	d, err := h.topology.Draft(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

// startDraft is Edit draft: the draft, started from the newest published version when there is none.
func (h *topologyHandler) startDraft(w http.ResponseWriter, r *http.Request) {
	actor, err := actorID(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	d, err := h.topology.StartDraft(r.Context(), actor)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (h *topologyHandler) discard(w http.ResponseWriter, r *http.Request) {
	actor, err := actorID(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := h.topology.Discard(r.Context(), actor); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// saveGroup saves a group of the draft whole, by the code in its address.
func (h *topologyHandler) saveGroup(w http.ResponseWriter, r *http.Request) {
	actor, g, ok := withBody[topology.Group](w, r)
	if !ok {
		return
	}
	if g.Code != r.PathValue("code") {
		writeError(w, r, fmt.Errorf("%w: the code is the address's", topology.ErrInvalidItem))
		return
	}
	d, err := h.topology.SaveGroup(r.Context(), g, actor)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

// saveTag saves a tag of the draft whole, by the code in its address.
func (h *topologyHandler) saveTag(w http.ResponseWriter, r *http.Request) {
	actor, x, ok := withBody[topology.Tag](w, r)
	if !ok {
		return
	}
	if x.Code != r.PathValue("code") {
		writeError(w, r, fmt.Errorf("%w: the code is the address's", topology.ErrInvalidItem))
		return
	}
	d, err := h.topology.SaveTag(r.Context(), x, actor)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (h *topologyHandler) deleteGroup(w http.ResponseWriter, r *http.Request) {
	h.deleteItem(w, r, h.topology.DeleteGroup)
}

func (h *topologyHandler) deleteTag(w http.ResponseWriter, r *http.Request) {
	h.deleteItem(w, r, h.topology.DeleteTag)
}

func (h *topologyHandler) deleteItem(w http.ResponseWriter, r *http.Request, del func(ctx context.Context, code string, actor uuid.UUID) (topology.DraftView, error)) {
	actor, err := actorID(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	d, err := del(r.Context(), r.PathValue("code"), actor)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

// publishDraft is Publish's body: when the draft the editor reviewed was last saved.
type publishDraft struct {
	Seen time.Time `json:"seen"`
}

func (h *topologyHandler) publish(w http.ResponseWriter, r *http.Request) {
	actor, req, ok := withBody[publishDraft](w, r)
	if !ok {
		return
	}
	v, err := h.topology.Publish(r.Context(), req.Seen, actor)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// saveLayout saves where groups sit on the canvas: {code: {x, y}} for the groups moved (Q5b, WARE-81).
func (h *topologyHandler) saveLayout(w http.ResponseWriter, r *http.Request) {
	actor, places, ok := withBody[map[string]topology.Point](w, r)
	if !ok {
		return
	}
	d, err := h.topology.SaveLayout(r.Context(), places, actor)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}
