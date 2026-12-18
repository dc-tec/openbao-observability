package main

import (
	"strings"
	"testing"
)

func TestIndexedDiagnostics(t *testing.T) {
	valid := `{"result":{"openbao_namespace":"team-a","value":"1"}}
{"result":{"openbao_namespace":"team-b","value":"0"}}`
	collision := `{"result":{"openbao_namespace":"team-a","value":"7","scrape_scheme":"http",` +
		`"scrape_metrics_path":"/v1/sys/metrics"}}
{"result":{"openbao_namespace":"team-b","value":"11","scrape_scheme":"existing","scrape_metrics_path":"/existing"}}`
	catalog := `{"result":{"values(_dims)":["openbao_namespace","scrape_metrics_path","scrape_scheme"]}}`
	for _, tc := range []struct {
		name, ok, field string
		validate        func([]byte) error
	}{
		{"baseline", valid, "team-a", checkBaseline},
		{"collision", collision, "existing", checkCollisions},
		{"catalog", catalog, "scrape_scheme", checkCatalog},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.validate([]byte(tc.ok)); err != nil {
				t.Fatal(err)
			}
			for _, bad := range []string{"", "{", strings.ReplaceAll(tc.ok, tc.field, "removed")} {
				if err := tc.validate([]byte(bad)); err == nil {
					t.Fatal("incomplete or corrupted search results passed")
				}
			}
		})
	}
}

func TestAliasesPreserveExistingDimensions(t *testing.T) {
	before, after := baselineSeries(), candidateSeries()
	key := "vault_runtime_num_goroutines/team-b"
	after[key].Dimensions["scrape_metrics_path"] = metricPath
	if err := compareSeries(before, after); err == nil {
		t.Fatal("overwritten destination was masked")
	}
	if err := validateSeries(after, testTarget, true); err == nil {
		t.Fatal("collision guard failed")
	}
	plain := baselineSeries()
	plain["vault_core_active/team-a"].Dimensions["scrape_scheme"] = fixtureScheme
	if err := validateSeries(plain, testTarget, false); err == nil {
		t.Fatal("an alias without its source passed")
	}
}
