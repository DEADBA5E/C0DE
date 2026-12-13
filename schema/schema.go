package schema

import (
	"go/ast"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/DEADBA5E/C0DE/generated"
	"golang.org/x/tools/go/analysis"
)

const (
	Exemption = "// ! schema:"
	Suffix    = "_at"
	Type      = "DATETIME"
)

var Analyzer = &analysis.Analyzer{
	Doc:  "require embedded SQL tables to list columns in sorted order, and time columns to be " + Type + " (stored as db.Time) and named *" + Suffix,
	Name: "schema",
	Run:  run,
}

var (
	addColumn   = regexp.MustCompile(`(?is)\bALTER\s+TABLE\s+[^;]*?\bADD\s+(?:COLUMN\s+)?([^;]+)`)
	createTable = regexp.MustCompile(`(?is)\bCREATE\s+(?:TEMP\w*\s+)?TABLE\s+[^(;]*\(`)
	timeTypes   = map[string]bool{"DATE": true, "DATETIME": true, "TIME": true, "TIMESTAMP": true}
)

var tableConstraints = map[string]bool{"CHECK": true, "CONSTRAINT": true, "FOREIGN": true, "PRIMARY": true, "UNIQUE": true}

type column struct {
	declared string
	name     string
	offset   int
}

func run(pass *analysis.Pass) (any, error) {
	seen := map[string]bool{}
	for _, file := range pass.Files {
		if generated.File(file) {
			continue
		}
		dir := filepath.Dir(pass.Fset.Position(file.Pos()).Filename)
		for _, group := range file.Comments {
			if exempt(group) {
				continue
			}
			for _, c := range group.List {
				patterns, ok := strings.CutPrefix(c.Text, "//go:embed ")
				if !ok {
					continue
				}
				for _, pattern := range strings.Fields(patterns) {
					matches, err := filepath.Glob(filepath.Join(dir, strings.TrimPrefix(strings.Trim(pattern, "\"`"), "all:")))
					if err != nil {
						return nil, err
					}
					for _, match := range matches {
						if err := filepath.WalkDir(match, func(path string, d fs.DirEntry, err error) error {
							if err != nil || d.IsDir() || !strings.HasSuffix(path, ".sql") || seen[path] {
								return err
							}
							seen[path] = true
							return checkFile(pass, path)
						}); err != nil {
							return nil, err
						}
					}
				}
			}
		}
	}
	return nil, nil
}

func exempt(group *ast.CommentGroup) bool {
	return slices.ContainsFunc(group.List, func(c *ast.Comment) bool { return strings.HasPrefix(c.Text, Exemption) })
}

func checkFile(pass *analysis.Pass, path string) error {
	content, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	file := pass.Fset.AddFile(path, -1, len(content))
	file.SetLinesForContent(content)
	tables, added := parse(string(content))
	for _, t := range tables {
		if t.misplaced >= 0 {
			pass.Reportf(file.Pos(t.misplaced), "schema: table constraints must follow the columns")
		}
		cols := t.columns
		for i := 1; i < len(cols); i++ {
			if prev, col := cols[i-1], cols[i]; strings.ToLower(col.name) < strings.ToLower(prev.name) {
				pass.Reportf(file.Pos(col.offset), "schema: column %s: columns must be sorted; move it before %s", col.name, prev.name)
				break
			}
		}
		added = append(added, cols...)
	}
	for _, col := range added {
		if problem := check(col.name, col.declared); problem != "" {
			pass.Reportf(file.Pos(col.offset), "schema: column %s: %s", col.name, problem)
		}
	}
	return nil
}

func check(name, declared string) string {
	fields := strings.Fields(declared)
	typeName := ""
	if len(fields) > 0 {
		typeName = fields[0]
	}
	isTime := timeTypes[strings.ToUpper(typeName)]
	switch {
	case strings.HasSuffix(strings.ToLower(name), Suffix) && typeName != Type:
		return "columns ending in " + Suffix + " must be " + Type + " (uppercase: sqlc maps only that spelling to db.Time)"
	case isTime && typeName != Type:
		return "time columns must be " + Type + " (uppercase: sqlc maps only that spelling to db.Time)"
	case isTime && !strings.HasSuffix(name, Suffix):
		return "time columns must end in " + Suffix
	}
	return ""
}

type table struct {
	columns   []column
	misplaced int
}

func parse(sql string) (tables []table, added []column) {
	sql = blankComments(sql)
	for _, loc := range createTable.FindAllStringIndex(sql, -1) {
		t := table{misplaced: -1}
		constraint := -1
		for _, def := range definitions(sql, loc[1]) {
			col, ok := parseColumn(sql, def[0], def[1])
			switch {
			case !ok && constraint < 0:
				constraint = def[0] + len(sql[def[0]:def[1]]) - len(strings.TrimLeft(sql[def[0]:def[1]], " \t\r\n"))
			case ok && constraint >= 0 && t.misplaced < 0:
				t.misplaced = constraint
			}
			if ok {
				t.columns = append(t.columns, col)
			}
		}
		tables = append(tables, t)
	}
	for _, m := range addColumn.FindAllStringSubmatchIndex(sql, -1) {
		if col, ok := parseColumn(sql, m[2], m[3]); ok {
			added = append(added, col)
		}
	}
	return tables, added
}

func blankComments(sql string) string {
	out := []byte(sql)
	var quote byte
	for i := 0; i < len(out); i++ {
		switch {
		case quote != 0:
			if out[i] == quote {
				quote = 0
			}
		case out[i] == '\'' || out[i] == '"' || out[i] == '`':
			quote = out[i]
		case strings.HasPrefix(sql[i:], "--"):
			for ; i < len(out) && out[i] != '\n'; i++ {
				out[i] = ' '
			}
		case strings.HasPrefix(sql[i:], "/*"):
			end := len(out)
			if j := strings.Index(sql[i+2:], "*/"); j >= 0 {
				end = i + 2 + j + 2
			}
			for ; i < end; i++ {
				if out[i] != '\n' {
					out[i] = ' '
				}
			}
			i--
		}
	}
	return string(out)
}

func definitions(sql string, start int) [][2]int {
	var defs [][2]int
	depth, from := 0, start
	var quote byte
	for i := start; i < len(sql); i++ {
		switch ch := sql[i]; {
		case quote != 0:
			if ch == quote {
				quote = 0
			}
		case ch == '\'' || ch == '"' || ch == '`':
			quote = ch
		case ch == '(':
			depth++
		case ch == ')' && depth == 0:
			return append(defs, [2]int{from, i})
		case ch == ')':
			depth--
		case ch == ',' && depth == 0:
			defs = append(defs, [2]int{from, i})
			from = i + 1
		}
	}
	return defs
}

func parseColumn(sql string, start, end int) (column, bool) {
	def := sql[start:end]
	trimmed := strings.TrimLeft(def, " \t\r\n")
	fields := strings.Fields(trimmed)
	if len(fields) == 0 || tableConstraints[strings.ToUpper(fields[0])] {
		return column{}, false
	}
	name := strings.Trim(fields[0], "\"`[]")
	return column{declared: strings.TrimSpace(trimmed[len(fields[0]):]), name: name, offset: start + len(def) - len(trimmed)}, true
}
