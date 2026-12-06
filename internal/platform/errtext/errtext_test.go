package errtext

import (
	"errors"
	"fmt"
	"testing"

	"github.com/remisb/foundation/kit/apperr"
)

func TestOf(t *testing.T) {
	taken := apperr.New(apperr.Conflict, "supplier.code_taken", "supplier code already in use")
	for _, c := range []struct {
		err  error
		want string
	}{
		{taken, "supplier code already in use"},
		{fmt.Errorf("%w: code ABC", taken), "supplier code already in use: code ABC"},
		{fmt.Errorf("line 3: %w; nothing imported", taken), "line 3: supplier code already in use; nothing imported"},
		{errors.New("boom"), "boom"},
	} {
		if got := Of(c.err); got != c.want {
			t.Errorf("Of(%v) = %q, want %q", c.err, got, c.want)
		}
	}
}
