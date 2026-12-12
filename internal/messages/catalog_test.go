package messages

import (
	"slices"
	"testing"
)

func TestCommands(t *testing.T) {
	wantNames := []string{
		"start",
		"help",
		"new",
		"list",
		"settings",
		"history",
		"cancel",
		"reset",
		"privacy",
	}

	commands := Commands()
	if len(commands) != len(wantNames) {
		t.Fatalf("Commands() length = %d, want %d", len(commands), len(wantNames))
	}

	names := make([]string, 0, len(commands))
	for _, command := range commands {
		names = append(names, command.Name)

		if command.Description == "" {
			t.Errorf("command %q has an empty description", command.Name)
		}
	}

	if !slices.Equal(names, wantNames) {
		t.Errorf("Commands() names = %q, want %q", names, wantNames)
	}
}

func TestMenuKeyboard(t *testing.T) {
	want := [][]string{
		{MenuAddMed, MenuMyMeds},
		{MenuHistory, MenuSettings},
	}

	got := MenuKeyboard()
	if len(got) != len(want) {
		t.Fatalf("MenuKeyboard() rows = %d, want %d", len(got), len(want))
	}

	for index := range got {
		if !slices.Equal(got[index], want[index]) {
			t.Errorf("MenuKeyboard() row %d = %q, want %q", index, got[index], want[index])
		}
	}
}

func TestMenuCommand(t *testing.T) {
	tests := []struct {
		label string
		want  string
	}{
		{label: MenuAddMed, want: "new"},
		{label: MenuMyMeds, want: "list"},
		{label: MenuHistory, want: "history"},
		{label: MenuSettings, want: "settings"},
	}

	for _, tt := range tests {
		t.Run(tt.label, func(t *testing.T) {
			got, ok := MenuCommand(tt.label)
			if !ok || got != tt.want {
				t.Errorf("MenuCommand(%q) = %q, %t, want %q, true", tt.label, got, ok, tt.want)
			}
		})
	}

	for _, label := range []string{"", "Добавить", "/new", "история"} {
		if got, ok := MenuCommand(label); ok {
			t.Errorf("MenuCommand(%q) = %q, true, want false", label, got)
		}
	}
}
