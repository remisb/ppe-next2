package role

import (
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/remisb/foundation/access"
	"github.com/remisb/foundation/kit"
	"github.com/remisb/foundation/kit/apperr"
)

// Every answer access can give is this package's, so the API's answers keep
// their codes and texts (TestErrorBodiesUnchanged pins them).
func TestTranslateAccess(t *testing.T) {
	locked, editable := &Role{Locked: true}, &Role{Locked: false}
	gate := apperr.New(apperr.NotFound, "not_found", "not found")
	invalid := apperr.Invalidf("access.invalid", "name", "must be 1 to 100 characters")
	for name, tc := range map[string]struct {
		err  error
		cur  *Role
		want error
	}{
		"no such role":            {access.ErrRoleNotFound, nil, ErrNotFound},
		"name taken":              {access.ErrRoleNameTaken, nil, ErrNameTaken},
		"in use":                  {access.ErrRoleInUse, editable, ErrInUse},
		"Administrator":           {access.ErrBuiltin, locked, ErrBuiltIn},
		"another built-in":        {access.ErrBuiltin, editable, ErrInvalid},
		"containment":             {access.ErrContainment, nil, ErrNotPermitted},
		"step-up":                 {access.ErrStepUp, nil, ErrNotPermitted},
		"the last guardian":       {access.ErrLastGuardian, nil, ErrNotPermitted},
		"the gate":                {gate, nil, ErrNotPermitted},
		"access's validation":     {invalid, nil, ErrInvalid},
		"this package's own rule": {fieldError("permissions", "need x"), nil, ErrInvalid},
	} {
		if got := translateAccess(tc.err, tc.cur); !errors.Is(got, tc.want) {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
	if translateAccess(nil, nil) != nil {
		t.Error("nil")
	}
	other := errors.New("storage down")
	if got := translateAccess(other, nil); got != other {
		t.Errorf("an unknown error = %v, want it as it is", got)
	}
}

func TestGrantError(t *testing.T) {
	fk := &pgconn.PgError{Code: "23503", ConstraintName: "grants_role_id_fkey"}
	for name, tc := range map[string]struct {
		err  error
		want error
	}{
		"the last guardian": {access.ErrLastGuardian, ErrLastGuardian},
		"no such role":      {access.ErrRoleNotFound, ErrUnknownRole},
		"a role deleted":    {fk, ErrUnknownRole},
		"containment":       {access.ErrContainment, ErrNotPermitted},
		"step-up":           {access.ErrStepUp, ErrNotPermitted},
		"the gate":          {apperr.New(apperr.NotFound, "not_found", "not found"), ErrNotPermitted},
	} {
		if got := grantError(tc.err); !errors.Is(got, tc.want) {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
	if grantError(nil) != nil {
		t.Error("nil")
	}
}

// identity registers the user actions PPE's catalogue holds (A12-4b), and
// the built-ins holding a permission of SecondFactorPermissions ask a
// second factor (A12-5b): Administrator, Personnel Documents and
// Employment Documents.
func TestRegistryHasIdentitysActionsAndBuiltinsNeedMFAByPermission(t *testing.T) {
	reg, err := Registry()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []Permission{UsersRead, UsersManage} {
		if _, ok := reg.Action(kit.Action(p)); !ok {
			t.Errorf("%s is not registered", p)
		}
	}
	if w, _ := reg.Action(kit.Action(UsersManage)); !slices.Contains(w.Implies, kit.Action(UsersRead)) {
		t.Errorf("%s is identity's: %+v", UsersManage, w)
	}
	for _, b := range accessBuiltins() {
		want := b.Key == KeyAdmin || b.Key == KeyPersonnel || b.Key == KeyEmployment
		if b.RequiresMFA != want {
			t.Errorf("%s requires a second factor: %v, want %v", b.Key, b.RequiresMFA, want)
		}
	}
}
