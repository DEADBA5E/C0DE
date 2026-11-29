package main

import (
	"dead/code/comment"
	"dead/code/errs"
	"dead/code/spec"
	"golang.org/x/tools/go/analysis/unitchecker"
)

func main() { unitchecker.Main(comment.Analyzer, errs.Analyzer, spec.Analyzer) }
