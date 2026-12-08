package main

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/remisb/foundation/identity"

	"github.com/remisb/ppe-next2/internal/domain/user"
)

// resetSecondFactor is -reset-second-factor <email> (make
// prod-reset-second-factor): the authenticator app and recovery codes of the
// live user with that email cleared, and their sign-ins ended, as the
// system (user.Service.ResetSecondFactorByCommand). It is how an
// Administrator who lost their phone, and their recovery codes, gets back
// in: the next sign-in sets up a new authenticator (docs/deployment.md).
func resetSecondFactor(ctx context.Context, users *user.Service, email string, out io.Writer) error {
	u, err := users.ByEmail(ctx, email)
	if errors.Is(err, user.ErrNotFound) {
		return fmt.Errorf("no user with email %s", email)
	}
	if err != nil {
		return err
	}
	err = users.ResetSecondFactorByCommand(ctx, u.ID)
	if errors.Is(err, identity.ErrNoTOTPToReset) {
		return fmt.Errorf("%s has no authenticator app to reset", u.Email)
	}
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "cleared the authenticator app and recovery codes of %s and ended their sign-ins: they set up a new one at their next sign-in\n", u.Email)
	return err
}
