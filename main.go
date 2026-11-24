// Command testifier rewrites standard library test guards into calls to
// github.com/stretchr/testify/require.
//
// Usage:
//
//	testifier ./...              # report
//	testifier -fix -diff ./...   # show what would change
//	testifier -fix ./...         # rewrite in place
package main

import (
	"golang.org/x/tools/go/analysis/singlechecker"

	"github.com/etisserant/testifier/analyzer"
)

func main() { singlechecker.Main(analyzer.Analyzer) }
