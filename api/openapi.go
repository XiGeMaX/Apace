package api

import (
	_ "embed"
	"encoding/json"
	"sync"

	"gopkg.in/yaml.v3"
)

//go:embed openapi.yaml
var Spec []byte

var (
	jsonOnce sync.Once
	jsonSpec []byte
	jsonErr  error
)

func JSON() ([]byte, error) {
	jsonOnce.Do(func() {
		var document any
		if err := yaml.Unmarshal(Spec, &document); err != nil {
			jsonErr = err
			return
		}
		jsonSpec, jsonErr = json.Marshal(document)
	})
	return jsonSpec, jsonErr
}
