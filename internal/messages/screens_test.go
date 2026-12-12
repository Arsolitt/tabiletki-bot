package messages

import (
	"strings"
	"testing"
)

func TestHelpListsEveryCommand(t *testing.T) {
	texts := CoreRU()
	lines := strings.Split(texts.Help, "\n")

	if len(lines) != len(Commands()) {
		t.Fatalf("help lines = %d, want one per command", len(lines))
	}

	for index, cmd := range Commands() {
		if !strings.HasPrefix(lines[index], "/"+cmd.Name+" ") {
			t.Fatalf("help line %d = %q, want the command %q", index, lines[index], cmd.Name)
		}

		if !strings.Contains(lines[index], cmd.Description) {
			t.Fatalf("help line %d = %q, want the description %q", index, lines[index], cmd.Description)
		}
	}
}

func TestPrivacyHasFourParagraphs(t *testing.T) {
	texts := CoreRU()
	paragraphs := strings.Split(texts.Privacy, "\n\n")

	if len(paragraphs) != 4 {
		t.Fatalf("privacy paragraphs = %d, want 4", len(paragraphs))
	}

	for index, paragraph := range paragraphs {
		if strings.TrimSpace(paragraph) == "" {
			t.Fatalf("privacy paragraph %d is empty", index)
		}
	}

	if !strings.Contains(paragraphs[3], "/reset") {
		t.Fatalf("last privacy paragraph = %q, want the deletion command", paragraphs[3])
	}
}
