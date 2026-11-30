package generated

import (
	"go/ast"
	"strings"
)

const GoXMarker = "// Managed by GoX "

func File(file *ast.File) bool {
	if ast.IsGenerated(file) {
		return true
	}
	for _, group := range file.Comments {
		if group.Pos() > file.Package {
			break
		}
		for _, c := range group.List {
			if strings.HasPrefix(c.Text, GoXMarker) {
				return true
			}
		}
	}
	return false
}
