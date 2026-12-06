// Package errtext is an error's text as PPE shows it, in an answer, a job's
// last error or a command's output (A11-6): the foundation's kit/apperr
// Error() reads "code: detail", and PPE's text has always been the detail,
// with whatever wraps it.
package errtext

import (
	"strings"

	"github.com/remisb/foundation/kit/apperr"
)

// Of is err's text with its kit/apperr error's "code: detail" read as the
// detail alone ("invalid supplier: code is required"); any other error's text
// as it is.
func Of(err error) string {
	msg := err.Error()
	if e, ok := apperr.As(err); ok {
		msg = strings.Replace(msg, e.Error(), e.Detail, 1)
	}
	return msg
}
