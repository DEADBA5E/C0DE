package main

import (
	"dead/code/analyzers"
	"golang.org/x/tools/go/analysis/unitchecker"
)

func main() { unitchecker.Main(analyzers.All...) }
