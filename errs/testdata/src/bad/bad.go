package bad

import (
	"errors" // want `use github.com/cockroachdb/errors instead of errors`
	"fmt"

	pkgerrors "github.com/pkg/errors" // want `use github.com/cockroachdb/errors instead of github.com/pkg/errors`
	"golang.org/x/xerrors"            // want `use github.com/cockroachdb/errors instead of golang.org/x/xerrors`
)

var (
	a = errors.New("a")
	b = pkgerrors.New("b")
	c = xerrors.New("c")
	d = fmt.Errorf("d: %w", a) // want `instead of fmt.Errorf`
	e = fmt.Errorf             // want `instead of fmt.Errorf`
)
