package analyzer_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/etisserant/testifier/analyzer"
)

func TestAnalyzer(t *testing.T) {
	analysistest.RunWithSuggestedFixes(t, analysistest.TestData(), analyzer.Analyzer,
		"guards", "reuse", "elses", "eager", "cmptaken", "oldgo", "refused", "single", "stdonly", "aliased")
}
