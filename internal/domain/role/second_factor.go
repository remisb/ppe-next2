package role

import (
	"slices"

	"github.com/remisb/foundation/kit"
)

// SecondFactorPermissions are the permissions whose holders sign in with a
// second factor, an authenticator app's code (A12-5b): managing users or
// roles, and seeing or keeping identity or employment documents. A role,
// built-in or custom, holding any of them needs one of everyone holding it.
var SecondFactorPermissions = []Permission{
	UsersManage, RolesManage,
	PersonnelDocumentsRead, PersonnelDocumentsManage,
	VaultEmploymentRead, VaultEmploymentManage,
}

// NeedsSecondFactor reports whether perms hold one of
// SecondFactorPermissions.
func NeedsSecondFactor(perms []Permission) bool {
	return slices.ContainsFunc(perms, func(p Permission) bool { return slices.Contains(SecondFactorPermissions, p) })
}

// HeldNeedsSecondFactor is NeedsSecondFactor of the actions access says a
// user holds: what ppeidentity asks at sign-in, which knows no domain.
func HeldNeedsSecondFactor(held []kit.Action) bool {
	return NeedsSecondFactor(permissionsOf(held))
}
