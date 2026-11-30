package sorted

import "fmt"

type Good struct {
	fmt.Stringer
	alpha string
	beta  int
}

type Fields struct {
	zeta  string // want `struct fields must be sorted`
	alpha int
}

type Embedded struct {
	name string // want `struct fields must be sorted`
	fmt.Stringer
}

type Names struct {
	b, a int // want `struct fields must be sorted`
}

type Positional struct {
	z string // want `key its positional literals to enable the fix`
	a string
}

var positional = Positional{"z", "a"}

type Methods interface {
	Zeta() // want `interface methods must be sorted`
	Alpha()
}

type Constraint interface {
	~int | ~string
}

var literal = Good{beta: 1, alpha: "a"} // want `keyed literal elements must be sorted by key`

var counts = map[int]string{10: "ten", 2: "two"} // want `keyed literal elements must be sorted by key`

var effects = map[string]string{"b": fmt.Sprint(1), "a": "a"} // want `keyed literal elements must be sorted by key`

const (
	zulu  = "z" // want `const block must be sorted by name`
	alpha = "a"
)

var flags = map[bool]string{true: "yes", false: "no"}

var mixed = map[any]string{"b": "s", 1: "i"}

type Tagged struct {
	Zeta  string `json:"zeta"` // want `it has field tags`
	Alpha string `json:"alpha"`
}

const (
	second = iota
	first
)

var (
	beta  = 2 // want `var block must be sorted by name`
	alpha2 = 1
)

func local() {
	_ = struct {
		y int // want `struct fields must be sorted`
		x int
	}{}
}

var commented = map[string]int{
	"b": 2, // ! second // want `keyed literal elements must be sorted by key`
	"a": 1,
}

// ! unsorted: wire order matters
type Wire struct {
	z int
	a int
}

var wire = Good{ // ! unsorted: kept as written
	beta:  1,
	alpha: "a",
}
