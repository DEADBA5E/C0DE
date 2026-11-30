package sibling

type Pair struct {
	z string // want `key its positional literals to enable the fix`
	a string
}

type Nested struct {
	z string // want `key its positional literals to enable the fix`
	a string
}

type Key struct {
	z string // want `key its positional literals to enable the fix`
	a string
}
