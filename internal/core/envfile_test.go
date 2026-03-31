package core

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestEnvFileReadMissingReturnsEmptyMap(t *testing.T) {
	envFile := filepath.Join(t.TempDir(), "missing.env")

	values, err := ReadSimpleEnvFile(envFile)
	if err != nil {
		t.Fatalf("ReadSimpleEnvFile() error = %v, want nil", err)
	}
	if len(values) != 0 {
		t.Fatalf("len(ReadSimpleEnvFile()) = %d, want 0", len(values))
	}
}

func TestEnvFileWriteReadRoundTrip(t *testing.T) {
	envFile := filepath.Join(t.TempDir(), ".env")
	want := map[string]string{
		"ALPHA": "1",
		"BETA":  "two words",
		"GAMMA": "",
	}

	if err := WriteSimpleEnvFile(envFile, want); err != nil {
		t.Fatalf("WriteSimpleEnvFile() error = %v", err)
	}

	got, err := ReadSimpleEnvFile(envFile)
	if err != nil {
		t.Fatalf("ReadSimpleEnvFile() error = %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ReadSimpleEnvFile() = %#v, want %#v", got, want)
	}
}

func TestEnvFileReadSkipsInvalidLines(t *testing.T) {
	envFile := filepath.Join(t.TempDir(), ".env")
	content := "VALID=ok\nmissing_equals\n1INVALID=nope\nALSO_VALID=value\n"
	if err := os.WriteFile(envFile, []byte(content), 0o600); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	got, err := ReadSimpleEnvFile(envFile)
	if err != nil {
		t.Fatalf("ReadSimpleEnvFile() error = %v", err)
	}

	want := map[string]string{
		"VALID":      "ok",
		"ALSO_VALID": "value",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ReadSimpleEnvFile() = %#v, want %#v", got, want)
	}
}

func TestEnvFileWriteSortsKeys(t *testing.T) {
	envFile := filepath.Join(t.TempDir(), ".env")
	values := map[string]string{
		"ZETA":  "3",
		"ALPHA": "1",
		"BETA":  "2",
	}

	if err := WriteSimpleEnvFile(envFile, values); err != nil {
		t.Fatalf("WriteSimpleEnvFile() error = %v", err)
	}

	content, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatalf("os.ReadFile() error = %v", err)
	}

	want := "ALPHA=1\nBETA=2\nZETA=3\n"
	if string(content) != want {
		t.Fatalf("written content = %q, want %q", string(content), want)
	}
}
