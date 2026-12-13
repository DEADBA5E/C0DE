//go:build !never

// Package comments is a fixture. // want `comments must start with "// !"`
package comments

// ! Allowed because of the prefix.
var allowed = 1

var trailing = 2 // want `comments must start with "// !"`

var block = 3 /* want `comments must start with "// !"` */

var marked = 4 // ! allowed trailing

//go:noinline
func directive() {}

//export exported
func exported() {}

var missingSpace = 5 //! missing space // want `comments must start with "// !"`

// ! A marked comment before a directive keeps gofmt's separator.
//
//go:noinline
func separated() {}
