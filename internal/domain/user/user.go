package user

import (
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/remisb/ppe-next2/internal/email"
)

// Limits of a user's fields, in bytes.
const (
	maxNameLen = 200
	// bcrypt ignores input past 72 bytes; reject rather than silently truncate.
	minPasswordLen = 8
	maxPasswordLen = 72
)

// User is an account that can sign in: PPE's row (the name, language and
// who changed it), with what the foundation's identity module holds of it
// since A12-4b (the email, whether it may sign in, and the password, which
// never leaves identity).
type User struct {
	ID    uuid.UUID `json:"id"`
	Email string    `json:"email"`
	Name  string    `json:"name"`
	// RoleIDs are the roles the user holds (tenant-wide grants in access), in id order.
	RoleIDs  []uuid.UUID `json:"role_ids"`
	IsActive bool        `json:"is_active"`
	// SecondFactor is derived: the user has an authenticator app (identity's
	// confirmed TOTP, A12-5b).
	SecondFactor bool `json:"second_factor"`
	// Language is the user's interface language (LangEnglish, LangLithuanian or
	// LangRussian); each user sets their own.
	Language        string     `json:"language"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	DeletedAt       *time.Time `json:"deleted_at,omitempty"`
	CreatedByUserID uuid.UUID  `json:"created_by_user_id"`
	UpdatedByUserID uuid.UUID  `json:"updated_by_user_id"`
	DeletedByUserID *uuid.UUID `json:"deleted_by_user_id,omitempty"`
}

// Interface languages. English is every account's default.
const (
	LangEnglish    = "en"
	LangLithuanian = "lt"
	LangRussian    = "ru"
)

// validateLanguage accepts only the interface languages the app has.
func validateLanguage(lang string) error {
	switch lang {
	case LangEnglish, LangLithuanian, LangRussian:
		return nil
	}
	return fieldError("language", "must be en, lt or ru")
}

// Deleted reports whether the user has been soft-deleted.
func (u User) Deleted() bool { return u.DeletedAt != nil }

// HasRole reports whether the user holds role id.
func (u User) HasRole(id uuid.UUID) bool { return slices.Contains(u.RoleIDs, id) }

// CreateParams are the client-settable fields of a new user.
type CreateParams struct {
	Email    string
	Name     string
	Password string
	RoleIDs  []uuid.UUID
}

// Normalize trims the email (lower case) and name, and de-duplicates and
// sorts the role ids.
func (p *CreateParams) Normalize() {
	p.Email = normalizeEmail(p.Email)
	p.Name = strings.TrimSpace(p.Name)
	p.RoleIDs = normalizeRoleIDs(p.RoleIDs)
}

// Validate normalizes p and checks the email, name, roles and password.
func (p *CreateParams) Validate() error {
	p.Normalize()
	if err := validateProfile(p.Email, p.Name, p.RoleIDs); err != nil {
		return err
	}
	return validatePassword(p.Password)
}

// UpdateParams replace every mutable profile field; clients send full state.
// Passwords change through SetPassword/ChangePassword, never here.
type UpdateParams struct {
	Email    string
	Name     string
	RoleIDs  []uuid.UUID
	IsActive bool
}

// Normalize is CreateParams.Normalize for an update.
func (p *UpdateParams) Normalize() {
	p.Email = normalizeEmail(p.Email)
	p.Name = strings.TrimSpace(p.Name)
	p.RoleIDs = normalizeRoleIDs(p.RoleIDs)
}

// Validate normalizes p and checks the email, name and roles.
func (p *UpdateParams) Validate() error {
	p.Normalize()
	return validateProfile(p.Email, p.Name, p.RoleIDs)
}

// normalizeRoleIDs de-duplicates and sorts role ids, so equal sets compare
// and store identically.
func normalizeRoleIDs(ids []uuid.UUID) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	slices.SortFunc(out, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	return out
}

// normalizeEmail trims s and puts it in lower case.
func normalizeEmail(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// validateProfile checks a bare email address, a name and at least one role,
// each within its limit.
func validateProfile(address, name string, roles []uuid.UUID) error {
	switch {
	case address == "":
		return fieldError("email", "is required")
	case len(address) > email.MaxLen:
		return fieldError("email", "is too long")
	case !email.Valid(address):
		return fieldError("email", "is not a valid address")
	}
	switch {
	case name == "":
		return fieldError("name", "is required")
	case len(name) > maxNameLen:
		return fieldError("name", "is too long")
	}
	if len(roles) == 0 {
		return fieldError("role_ids", "must contain at least one role")
	}
	if slices.Contains(roles, uuid.Nil) {
		return fieldError("role_ids", "contains unknown role")
	}
	return nil
}

// validatePassword checks a password's length: 8 to 72 bytes.
func validatePassword(pw string) error {
	switch {
	case len(pw) < minPasswordLen:
		return fieldError("password", "must be at least 8 characters")
	case len(pw) > maxPasswordLen:
		return fieldError("password", "must be at most 72 bytes")
	}
	return nil
}
