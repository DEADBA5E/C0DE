package comment

import (
	"go/ast"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/DEADBA5E/C0DE/generated"
	"golang.org/x/tools/go/analysis"
)

const Prefix = "// !"

var Analyzer = &analysis.Analyzer{
	Doc:  "reject comments unless prefixed with " + strconv.Quote(Prefix) + "; directives and generated files are exempt",
	Name: "comment",
	Run:  run,
}

var directive = regexp.MustCompile(`^//(line |extern |export |[a-z0-9]+:[a-z0-9])`)

func run(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		if generated.File(file) {
			continue
		}
		for _, group := range file.Comments {
			marked := slices.ContainsFunc(group.List, func(c *ast.Comment) bool { return strings.HasPrefix(c.Text, Prefix) })
			for _, c := range group.List {
				if !allowed(c.Text) && !(marked && c.Text == "//") {
					pass.Reportf(c.Slash, "comments must start with %q", Prefix)
				}
			}
		}
	}
	return nil, nil
}

func allowed(text string) bool {
	return strings.HasPrefix(text, Prefix) || directive.MatchString(text)
}
