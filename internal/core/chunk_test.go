package core

import (
	"reflect"
	"testing"

	"github.com/shinshin86/telegram-universal-bridge-go/internal/types"
)

func TestChunkTextReturnsSingleChunkWhenTextFits(t *testing.T) {
	got, err := ChunkText("short text", 20, types.ChunkModeLength)
	if err != nil {
		t.Fatalf("ChunkText() error = %v, want nil", err)
	}

	want := []string{"short text"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ChunkText() = %#v, want %#v", got, want)
	}
}

func TestChunkTextLengthModeHardCutsAtLimit(t *testing.T) {
	got, err := ChunkText("abcdefghij", 4, types.ChunkModeLength)
	if err != nil {
		t.Fatalf("ChunkText() error = %v, want nil", err)
	}

	want := []string{"abcd", "efgh", "ij"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ChunkText() = %#v, want %#v", got, want)
	}
}

func TestChunkTextNewlineModePrefersParagraphBreak(t *testing.T) {
	got, err := ChunkText("first line\n\nsecond part", 15, types.ChunkModeNewline)
	if err != nil {
		t.Fatalf("ChunkText() error = %v, want nil", err)
	}

	want := []string{"first line", "second part"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ChunkText() = %#v, want %#v", got, want)
	}
}

func TestChunkTextNewlineModeFallsBackToLineBreak(t *testing.T) {
	got, err := ChunkText("first line\nsecond part", 15, types.ChunkModeNewline)
	if err != nil {
		t.Fatalf("ChunkText() error = %v, want nil", err)
	}

	want := []string{"first line", "second part"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ChunkText() = %#v, want %#v", got, want)
	}
}

func TestChunkTextNewlineModeFallsBackToSpace(t *testing.T) {
	got, err := ChunkText("alpha bravo charlie", 12, types.ChunkModeNewline)
	if err != nil {
		t.Fatalf("ChunkText() error = %v, want nil", err)
	}

	want := []string{"alpha bravo", " charlie"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ChunkText() = %#v, want %#v", got, want)
	}
}

func TestChunkTextReturnsErrorWhenLimitIsLessThanOne(t *testing.T) {
	got, err := ChunkText("text", 0, types.ChunkModeLength)
	if err == nil {
		t.Fatal("ChunkText() error = nil, want non-nil")
	}
	if got != nil {
		t.Fatalf("ChunkText() chunks = %#v, want nil", got)
	}
}
