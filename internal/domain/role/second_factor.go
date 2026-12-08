package role

import "slices"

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
