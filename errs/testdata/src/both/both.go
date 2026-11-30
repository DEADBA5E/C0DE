package both

import (
	stderrors "errors" // want `use github.com/cockroachdb/errors instead of errors`

	"github.com/cockroachdb/errors"
)

var (
	a = stderrors.New("a")
	b = errors.New("b")
)
