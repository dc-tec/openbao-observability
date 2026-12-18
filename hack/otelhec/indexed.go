package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
)

// Keep the native query results even when a different assertion failed.
func (f *fixture) indexedDiagnostics(api *splunkAPI) error {
	const prefix = `| mstats latest(_value) AS value WHERE index=openbao_metrics metric_name=`
	checks := []struct {
		name, query string
		validate    func([]byte) error
	}{
		{"baseline", prefix + `vault_core_active BY openbao_namespace | sort openbao_namespace`, checkBaseline},
		{
			"dimensions", `| mcatalog values(_dims) WHERE index=openbao_metrics AND metric_name=vault_core_active`,
			checkCatalog,
		},
		{"collision", prefix + `vault_runtime_num_goroutines BY openbao_namespace scrape_scheme scrape_metrics_path ` +
			`| sort openbao_namespace`, checkCollisions},
	}
	var result error
	for _, check := range checks {
		body, err := api.query(check.query)
		if err != nil {
			result = errors.Join(result, err)
			continue
		}
		result = errors.Join(result, check.validate(body), f.write("splunk-"+check.name+"-search.jsonl", body))
	}
	return result
}

func checkBaseline(body []byte) error {
	rows, err := indexedResults(body)
	if err != nil {
		return err
	}
	if len(rows) != 2 || rows[0]["openbao_namespace"] != "team-a" || rows[0]["value"] != "1" ||
		rows[1]["openbao_namespace"] != collisionNamespace || rows[1]["value"] != "0" {
		return errors.New("native metric values do not match the two source namespaces")
	}
	return nil
}

func checkCollisions(body []byte) error {
	rows, err := indexedResults(body)
	if err != nil {
		return err
	}
	if len(rows) != 2 || rows[0]["openbao_namespace"] != "team-a" || rows[0]["value"] != "7" ||
		rows[1]["openbao_namespace"] != collisionNamespace || rows[1]["value"] != "11" {
		return errors.New("missing or incorrect namespace on the alias collision fixture")
	}
	return errors.Join(validateAliases(rows[0], true, false), validateAliases(rows[1], true, true))
}

// The export API can return either a list or a scalar for a multivalue field.
func checkCatalog(body []byte) error {
	required := map[string]bool{"scrape_scheme": true, "scrape_metrics_path": true, "openbao_namespace": true}
	decoder := json.NewDecoder(bytes.NewReader(body))
	for {
		var entry struct {
			Result map[string]json.RawMessage `json:"result"`
		}
		err := decoder.Decode(&entry)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		for _, raw := range entry.Result {
			var fields []string
			if json.Unmarshal(raw, &fields) != nil {
				var field string
				if err = json.Unmarshal(raw, &field); err != nil {
					return err
				}
				fields = []string{field}
			}
			for _, field := range fields {
				delete(required, field)
			}
		}
	}
	if len(required) != 0 {
		return errors.New("metric catalog lacks required dimensions")
	}
	return nil
}
