package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAttachmentPolicySanitizeUserControlledName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "angle brackets",
			input: "bad<name>.txt",
			want:  "bad_name_.txt",
		},
		{
			name:  "dot dot path",
			input: "../evil.txt",
			want:  "__evil.txt",
		},
		{
			name:  "path separators",
			input: "foo/bar\\baz",
			want:  "foo_bar_baz",
		},
		{
			name:  "null byte",
			input: "evil\x00name.txt",
			want:  "evil_name.txt",
		},
		{
			name:  "consecutive dots",
			input: "a..b...c",
			want:  "a_b_c",
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := SanitizeUserControlledName(tt.input)
			if got != tt.want {
				t.Fatalf("SanitizeUserControlledName(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestAttachmentPolicyAssertSendablePath(t *testing.T) {
	t.Parallel()

	t.Run("non-existent path returns nil", func(t *testing.T) {
		t.Parallel()

		stateDir := t.TempDir()
		filePath := filepath.Join(stateDir, "missing.txt")

		if err := AssertSendablePath(filePath, stateDir); err != nil {
			t.Fatalf("AssertSendablePath() error = %v, want nil", err)
		}
	})

	t.Run("path inside downloads returns nil", func(t *testing.T) {
		t.Parallel()

		stateDir := t.TempDir()
		downloadsDir := filepath.Join(stateDir, "downloads")
		if err := os.MkdirAll(downloadsDir, 0o755); err != nil {
			t.Fatalf("os.MkdirAll() error = %v", err)
		}

		filePath := filepath.Join(downloadsDir, "file.txt")
		if err := os.WriteFile(filePath, []byte("ok"), 0o600); err != nil {
			t.Fatalf("os.WriteFile() error = %v", err)
		}

		if err := AssertSendablePath(filePath, stateDir); err != nil {
			t.Fatalf("AssertSendablePath() error = %v, want nil", err)
		}
	})

	t.Run("path inside inbox returns nil", func(t *testing.T) {
		t.Parallel()

		stateDir := t.TempDir()
		inboxDir := filepath.Join(stateDir, "inbox")
		if err := os.MkdirAll(inboxDir, 0o755); err != nil {
			t.Fatalf("os.MkdirAll() error = %v", err)
		}

		filePath := filepath.Join(inboxDir, "file.txt")
		if err := os.WriteFile(filePath, []byte("ok"), 0o600); err != nil {
			t.Fatalf("os.WriteFile() error = %v", err)
		}

		if err := AssertSendablePath(filePath, stateDir); err != nil {
			t.Fatalf("AssertSendablePath() error = %v, want nil", err)
		}
	})

	t.Run(".env inside stateDir returns error", func(t *testing.T) {
		t.Parallel()

		stateDir := t.TempDir()
		filePath := filepath.Join(stateDir, ".env")
		if err := os.WriteFile(filePath, []byte("SECRET=1"), 0o600); err != nil {
			t.Fatalf("os.WriteFile() error = %v", err)
		}

		err := AssertSendablePath(filePath, stateDir)
		if err == nil {
			t.Fatal("AssertSendablePath() error = nil, want non-nil")
		}

		want := "refusing to send bridge state file: " + filePath
		if err.Error() != want {
			t.Fatalf("AssertSendablePath() error = %q, want %q", err.Error(), want)
		}
	})
}
