// Package security reads the security log (ADR 0003): sign-ins, failed
// attempts and how sessions end. Since A12-4b the foundation's identity
// module writes it, with the per-email sign-in limit, in its own schema
// (migration 0079); PPE's auth_events stays frozen a release. Service is the
// read side (the Security screen and its Overview), the access review, the
// email hash identity indexes emails by, and the purge.
package security

import "slices"

// Kind is what happened.
type Kind string

const (
	// KindSignIn: a sign-in succeeded and its session began.
	KindSignIn Kind = "sign_in"
	// KindSignInFailed: a sign-in refused; Reason says why.
	KindSignInFailed Kind = "sign_in_failed"
	// KindReauth: the password entered again in a sign-in, for a sensitive
	// action (a recent sign-in).
	KindReauth Kind = "reauth"
	// KindReauthFailed: a wrong password, or the per-email limit, at reauth.
	KindReauthFailed Kind = "reauth_failed"
	// KindSignedOut: Sign out on that browser.
	KindSignedOut Kind = "signed_out"
	// KindSessionEnded: ended from elsewhere, by a password change or reset,
	// deactivation, deletion or an administrator; Reason says which.
	KindSessionEnded Kind = "session_ended"
	// KindRefreshReused: a replaced refresh token came back, so a copy of the
	// cookie is in someone else's hands and the session was ended. Refresh
	// tokens went with A12-4b: the log keeps those from before.
	KindRefreshReused Kind = "refresh_reused"
	// KindSessionsEnded: the user signed out one of their other devices
	// (reason one) or every other (all_but_this), from Account (A12-4b,
	// identity's).
	KindSessionsEnded Kind = "sessions_ended"
	// KindPasswordSet: a new password, changed by the user (reason changed)
	// or set by someone who manages users (set_by_administrator, with the
	// actor); the user's other sign-ins end with it (A12-4b, identity's).
	KindPasswordSet Kind = "password_set"
	// KindPasswordFailed: a wrong current password, or the per-email limit,
	// at a password change (A12-4b, identity's); it counts towards the limit.
	KindPasswordFailed Kind = "password_failed"
)

// kinds is every Kind, in the Security screen filter's order: those
// identity writes for PPE (migration 0079 lists them, with others PPE
// never writes), and @ppe/api-client's SECURITY_KINDS mirrors them
// (TestWebClientListsTheKinds).
var kinds = []Kind{
	KindSignIn, KindSignInFailed, KindReauth, KindReauthFailed,
	KindSignedOut, KindSessionsEnded, KindSessionEnded, KindPasswordSet, KindPasswordFailed, KindRefreshReused,
}

// Kinds returns every Kind in filter order.
func Kinds() []Kind { return slices.Clone(kinds) }

// IsKind reports whether k is known.
func IsKind(k Kind) bool { return slices.Contains(kinds, k) }

// Why a sign-in, reauth or password change failed: identity's reasons
// (identity.Refused*), which the sign-in metric counts. A session_ended
// event's reason is why the session ended; sessions_ended's is one or
// all_but_this; password_set's changed or set_by_administrator.
const (
	// ReasonUnknownEmail: no live user has the email.
	ReasonUnknownEmail = "unknown_email"
	// ReasonNoPassword: the account has no password (the sync user).
	ReasonNoPassword = "no_password"
	// ReasonBadPassword: the password was wrong.
	ReasonBadPassword = "bad_password"
	// ReasonInactive: the right password for a deactivated account.
	ReasonInactive = "inactive"
	// ReasonTooManyAttempts: refused by the per-email limit before the
	// password was checked. Such attempts do not count towards the limit.
	ReasonTooManyAttempts = "too_many_attempts"
)
