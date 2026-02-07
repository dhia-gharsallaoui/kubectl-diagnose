package testutil

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
)

// LoadFixture reads a JSON fixture file from testdata/fixtures/.
func LoadFixture(name string) ([]byte, error) {
	_, filename, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(filename), "..", "..", "testdata", "fixtures")
	return os.ReadFile(filepath.Join(root, name))
}

// LoadFixtureAs reads a JSON fixture and unmarshals it.
func LoadFixtureAs(name string, v interface{}) error {
	data, err := LoadFixture(name)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}
