package audit

import "slices"

// Area groups the record types on the Audit log's filter.
type Area string

// The areas; areas below lists the entity types each covers.
const (
	AreaUsers     Area = "users"     // users and roles (access's roles and grants since A12-2a)
	AreaEmployees Area = "employees" // employees, their merges, photos and identity documents, kept scans and shared links
	AreaCatalogue Area = "catalogue" // items, their pictures and suppliers
	AreaItemSets  Area = "item_sets"
	AreaOrders    Area = "orders"
	AreaAssets    Area = "assets"   // Company Assets
	AreaVault     Area = "vault"    // Document Vault's documents and templates
	AreaSettings  Area = "settings" // Settings, AI settings, companies, mail templates, App Launcher's tiles and the qualifications topology
	AreaSecurity  Area = "security" // the access review
	AreaAudit     Area = "audit"    // the Audit log's own exports and purges
)

// The Audit log's own events: an export (audit.export) and a purge of events
// older than API_AUDIT_RETENTION.
const (
	// EventExported: an export, recorded before it is written, with its
	// format, days and filters.
	EventExported = "audit.exported"
	// EventPurged: a purge, by the system, with the first day kept and the rows.
	EventPurged = "audit.purged"
	// EntityLog is their entity type; each has an id of its own.
	EntityLog = "audit_log"
)

// areas lists every Area, in the Audit log filter's order, with the entity
// types written under it.
var areas = []struct {
	area     Area
	entities []string
}{
	{AreaUsers, []string{"user", "role", "access.role", "access.grant"}},
	{AreaEmployees, []string{"employee", "personnel_scan", "share"}},
	{AreaCatalogue, []string{"catalogue_item", "catalogue_picture", "supplier"}},
	{AreaItemSets, []string{"item_set"}},
	{AreaOrders, []string{"order"}},
	{AreaAssets, []string{"asset"}},
	{AreaVault, []string{"vault_document", "document_template"}},
	{AreaSettings, []string{"settings", "company", "mail_template", "app", "launcher.app", "qualifications_topology"}},
	{AreaSecurity, []string{"access_review"}},
	{AreaAudit, []string{EntityLog}},
}

// events is every event name the domains write, in the Audit log filter's
// order. The names are the domains' own constants (employee.EventCreated …);
// TestEveryDomainEventIsKnown in cmd/api checks the two agree, and the web's
// event registry (@ppe/audit) describes the same list.
var events = []string{
	"user.created", "user.updated", "user.roles_changed", "user.activated", "user.deactivated",
	"user.password_changed", "user.password_reset", "user.second_factor_reset", "user.deleted",
	"role.created", "role.updated", "role.deleted",
	"access.role_created", "access.role_updated", "access.role_deleted", "access.builtin_synced",
	"access.grant_added", "access.grant_removed",
	"employee.created", "employee.updated", "employee.sizes_changed", "employee.deleted",
	"employee.merged", "employee.merged_away", "employee.marked_distinct",
	"employee.employed", "employee.employment_changed", "employee.employment_ended", "employee.employment_removed",
	"employee.migris_submitted", "employee.migris_updated",
	"competence.qualifications_changed", "competence.topology_published", "competence.topology_draft_discarded", "competence.topology_lock_taken_over",
	"employee.photo_added", "employee.photo_uses_changed", "employee.photo_default_changed", "employee.photo_removed", "employee.photo_edited",
	"personnel.document_recorded", "personnel.document_superseded", "personnel.document_updated", "personnel.document_shown",
	"personnel.document_removed", "personnel.employment_ended", "personnel.employment_end_cleared",
	"personnel.hold_set", "personnel.hold_cleared", "personnel.file_shredded",
	"personnel.scan_kept", "personnel.scan_downloaded", "personnel.scan_removed",
	"share.created", "share.revoked",
	"catalogue.created", "catalogue.updated", "catalogue.price_changed",
	"catalogue.activated", "catalogue.deactivated", "catalogue.deleted", "catalogue.picture_changed",
	"supplier.created", "supplier.updated", "supplier.deleted",
	"item_set.created", "item_set.updated", "item_set.deleted",
	"order.ordered", "order.confirmation_link_created", "order.confirmation_link_opened", "order.given", "order.deleted",
	"order.employee_merged",
	"asset.registered", "asset.updated", "asset.status_changed", "asset.given", "asset.returned", "asset.marked_not_returned",
	"asset.signed_copy_uploaded", "asset.form_printed", "asset.activation_email_prepared", "asset.blocking_email_prepared",
	"asset.sim_codes_changed", "asset.sim_codes_shown",
	"vault.document_uploaded", "vault.version_added", "vault.document_updated", "vault.document_linked",
	"vault.document_unlinked", "vault.document_removed", "vault.document_opened", "vault.hold_set", "vault.hold_cleared",
	"vault.document_shredded", "vault.document_generated", "vault.document_archived",
	"document_template.created", "document_template.updated", "document_template.draft_saved", "document_template.published",
	"document_template.retired",
	"settings.company_changed", "settings.supplier_chat_changed", "settings.default_sim_provider_changed", "settings.sim_providers_changed",
	"settings.ai_changed", "settings.ai_key_set", "settings.ai_key_removed",
	"company.created", "company.updated", "company.made_default", "company.deleted",
	"mail_template.changed",
	"app.registered", "app.changed", "app.audience_changed", "app.moved",
	"app.version_published", "app.channel_moved", "app.channel_changed", "app.versions_pruned",
	"launcher.app_registered", "launcher.app_changed", "launcher.app_audience_changed", "launcher.app_moved",
	"launcher.version_published", "launcher.channel_moved", "launcher.versions_pruned",
	"access_review.completed",
	EventExported, EventPurged,
}

// Events returns every known event name.
func Events() []string { return slices.Clone(events) }

// Areas returns every Area in filter order.
func Areas() []Area {
	out := make([]Area, len(areas))
	for i, a := range areas {
		out[i] = a.area
	}
	return out
}

// IsEvent reports whether name is a known event.
func IsEvent(name string) bool { return slices.Contains(events, name) }

// AreaOf is the area of an entity type; "" for one no area lists.
func AreaOf(entityType string) Area {
	for _, a := range areas {
		if slices.Contains(a.entities, entityType) {
			return a.area
		}
	}
	return ""
}

// entitiesOf are the entity types of area; nil for an unknown one.
func entitiesOf(area Area) []string {
	for _, a := range areas {
		if a.area == area {
			return slices.Clone(a.entities)
		}
	}
	return nil
}
