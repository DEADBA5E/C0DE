package good

import (
	"fmt"

	"github.com/cockroachdb/errors"
)

var (
	a = errors.New("a")
	b = fmt.Sprintf("%v", a)
)
