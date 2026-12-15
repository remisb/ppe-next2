package main

import (
	"slices"
	"testing"

	"github.com/remisb/foundation/launcher"
	"github.com/remisb/ppe-next2/internal/aiusage"
	"github.com/remisb/ppe-next2/internal/audit"
	"github.com/remisb/ppe-next2/internal/competence/qualification"
	"github.com/remisb/ppe-next2/internal/competence/topology"
	"github.com/remisb/ppe-next2/internal/domain/asset"
	"github.com/remisb/ppe-next2/internal/domain/catalogue"
	"github.com/remisb/ppe-next2/internal/domain/company"
	"github.com/remisb/ppe-next2/internal/domain/employee"
	"github.com/remisb/ppe-next2/internal/domain/employeephoto"
	"github.com/remisb/ppe-next2/internal/domain/itemset"
	"github.com/remisb/ppe-next2/internal/domain/mailtemplate"
	"github.com/remisb/ppe-next2/internal/domain/order"
	"github.com/remisb/ppe-next2/internal/domain/role"
	"github.com/remisb/ppe-next2/internal/domain/settings"
	"github.com/remisb/ppe-next2/internal/domain/share"
	"github.com/remisb/ppe-next2/internal/domain/supplier"
	"github.com/remisb/ppe-next2/internal/domain/user"
	"github.com/remisb/ppe-next2/internal/personnel/document"
	"github.com/remisb/ppe-next2/internal/personnel/scan"
	"github.com/remisb/ppe-next2/internal/security"
	vaultdoc "github.com/remisb/ppe-next2/internal/vault/document"
	vaulttemplate "github.com/remisb/ppe-next2/internal/vault/template"
)

// TestEveryDomainEventIsKnown keeps audit's event catalogue, which the Audit
// log filters by and the apps describe, in step with what the domains write.
// A new event constant belongs both here and in audit.events.
func TestEveryDomainEventIsKnown(t *testing.T) {
	written := []string{
		user.EventCreated, user.EventUpdated, user.EventRolesChanged, user.EventActivated, user.EventDeactivated,
		user.EventPasswordChanged, user.EventPasswordReset, user.EventSecondFactorReset, user.EventDeleted,
		role.EventCreated, role.EventUpdated, role.EventDeleted, // history: access records them since A12-2a
		role.EventAccessRoleCreated, role.EventAccessRoleUpdated, role.EventAccessRoleDeleted, role.EventAccessBuiltinSynced,
		role.EventAccessGrantAdded, role.EventAccessGrantRemoved,
		employee.EventCreated, employee.EventUpdated, employee.EventSizesChanged, employee.EventDeleted,
		employee.EventMerged, employee.EventMergedAway, employee.EventMarkedDistinct,
		employee.EventEmployed, employee.EventEmploymentChanged, employee.EventEmploymentEnded, employee.EventEmploymentRemoved,
		employee.EventMigrisSubmitted, employee.EventMigrisUpdated,
		qualification.EventChanged, topology.EventPublished, topology.EventDraftDiscarded, topology.EventLockTakenOver,
		employeephoto.EventAdded, employeephoto.EventUsesChanged, employeephoto.EventDefaultChanged, employeephoto.EventRemoved, employeephoto.EventEdited,
		document.EventRecorded, document.EventSuperseded, document.EventUpdated, document.EventShown, document.EventRemoved,
		document.EventEmploymentEnded, document.EventEmploymentCleared, document.EventHoldSet, document.EventHoldCleared, document.EventFileShredded,
		scan.EventKept, scan.EventDownloaded, scan.EventRemoved,
		share.EventCreated, share.EventRevoked,
		catalogue.EventCreated, catalogue.EventUpdated, catalogue.EventPriceChanged,
		catalogue.EventActivated, catalogue.EventDeactivated, catalogue.EventDeleted, catalogue.EventPictureChanged,
		supplier.EventCreated, supplier.EventUpdated, supplier.EventDeleted,
		itemset.EventCreated, itemset.EventUpdated, itemset.EventDeleted,
		order.EventOrdered, order.EventLinkCreated, order.EventLinkOpened, order.EventGiven, order.EventDeleted,
		employee.EventOrderMoved,
		asset.EventRegistered, asset.EventUpdated, asset.EventStatusChanged, asset.EventGiven, asset.EventReturned,
		asset.EventMarkedNotReturned,
		asset.EventSignedCopyUploaded, asset.EventFormPrinted, asset.EventActivationEmailPrepared, asset.EventBlockingEmailPrepared,
		asset.EventSIMCodesChanged, asset.EventSIMCodesShown,
		vaultdoc.EventUploaded, vaultdoc.EventVersionAdded, vaultdoc.EventUpdated, vaultdoc.EventLinked,
		vaultdoc.EventUnlinked, vaultdoc.EventRemoved, vaultdoc.EventOpened, vaultdoc.EventHoldSet, vaultdoc.EventHoldCleared,
		vaultdoc.EventShredded, vaultdoc.EventGenerated, vaultdoc.EventArchived,
		vaulttemplate.EventCreated, vaulttemplate.EventUpdated, vaulttemplate.EventDraftSaved, vaulttemplate.EventPublished, vaulttemplate.EventRetired,
		settings.EventCompanyChanged, settings.EventSupplierChatChanged, settings.EventDefaultSIMProviderChanged, settings.EventSIMProvidersChanged,
		aiusage.EventSettingsChanged, aiusage.EventKeySet, aiusage.EventKeyRemoved,
		company.EventCreated, company.EventUpdated, company.EventMadeDefault, company.EventDeleted,
		mailtemplate.EventChanged,
		// applauncher's, before A15-3c: still read on a tile's Changes.
		"app.registered", "app.changed", "app.audience_changed", "app.moved",
		"app.version_published", "app.channel_moved", "app.channel_changed", "app.versions_pruned",
		launcher.EventRegistered, launcher.EventChanged, launcher.EventAudienceChanged, launcher.EventMoved,
		launcher.EventVersionPublished, launcher.EventChannelMoved, launcher.EventVersionsPruned,
		security.EventAccessReviewCompleted,
		audit.EventExported, audit.EventPurged,
	}
	if !slices.Equal(written, audit.Events()) {
		t.Errorf("the domains write %v, the catalogue lists %v", written, audit.Events())
	}
}

func TestAuditListRejectsUnknownParameters(t *testing.T) {
	api := newTestAPI(t)
	_, tok := api.userWith(t, role.KeyAdmin)
	for _, q := range []string{"?name=x", "?area=users&area=orders", "?actor=nope", "?area=payroll", "?after=zzz", "?page_size=x"} {
		if rec := api.do(t, "GET", "/api/v1/audit-events"+q, tok, nil); rec.Code != 400 {
			t.Errorf("%s: %d, want 400", q, rec.Code)
		}
	}
	if rec := api.do(t, "GET", "/api/v1/audit-events?area=users&page_size=10", tok, nil); rec.Code != 200 ||
		rec.Body.String() != "{\"events\":[],\"next\":null}\n" {
		t.Errorf("empty trail = %d %s", rec.Code, rec.Body)
	}
}
