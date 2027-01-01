package search

import (
	"slices"
	"testing"
)

var apps = []Item{
	{Name: "Visual Studio Installer", Aliases: []string{"setup"}},
	{Name: "Visual Studio Code", Aliases: []string{"Code"}},
	{Name: "Blend for Visual Studio"},
	{Name: "Visual Studio", Aliases: []string{"devenv"}},
	{Name: "Google Chrome", Aliases: []string{"chrome"}},
	{Name: "Iniciar Neverness to Everness"},
	{Name: "Neverness to Everness"},
	{Name: "Configuración"},
	{Name: "Calculadora", Aliases: []string{"WindowsCalculator"}},
	{Name: "Símbolo del sistema", Aliases: []string{"cmd", "Command Prompt"}},
	{Name: "Git CMD", Aliases: []string{"git-cmd"}},
	{Name: "Windows PowerShell"},
	{Name: "µTorrent"},
	{Name: "Need for Speed™ Unbound"},
	{Name: "VLC media player - reset preferences and cache files"},
	{Name: "VLC media player"},
	{Name: "PlayStation® Accessories"},
}

func testIndex() *Index {
	items := slices.Clone(apps)
	for i := range items {
		items[i].ID = items[i].Name
	}
	return New(items)
}

func TestSearchFirstResult(t *testing.T) {
	ix := testIndex()
	tests := []struct{ query, want string }{
		{"visual", "Visual Studio"},
		{"visual studio c", "Visual Studio Code"},
		{"code", "Visual Studio Code"},
		{"vscode", "Visual Studio Code"},
		{"vs code", "Visual Studio Code"},
		{"vsc", "Visual Studio Code"},
		{"studio visual", "Visual Studio"},
		{"code visual", "Visual Studio Code"},
		{"CHROME", "Google Chrome"},
		{"chorme", "Google Chrome"},
		{"gogle crome", "Google Chrome"},
		{"never", "Neverness to Everness"},
		{"configuracion", "Configuración"},
		{"configuración", "Configuración"},
		{"confguracion", "Configuración"},
		{"calculator", "Calculadora"},
		{"cmd", "Símbolo del sistema"},
		{"command prompt", "Símbolo del sistema"},
		{"simbolo", "Símbolo del sistema"},
		{"shell", "Windows PowerShell"},
		{"utorrent", "µTorrent"},
		{"need for speed unbound", "Need for Speed™ Unbound"},
		{"nfs", "Need for Speed™ Unbound"},
		{"vlc", "VLC media player"},
		{"playstation acc", "PlayStation® Accessories"},
		{"  chrome  ", "Google Chrome"},
	}
	for _, tt := range tests {
		got := ix.Search(tt.query)
		if len(got) == 0 || got[0] != tt.want {
			t.Errorf("Search(%q) = %q, want first %q", tt.query, got, tt.want)
		}
	}
}

func TestSearchNoResults(t *testing.T) {
	ix := testIndex()
	for _, query := range []string{"zzzz", "xq", "---", "chrome zzzz"} {
		if got := ix.Search(query); len(got) != 0 {
			t.Errorf("Search(%q) = %q, want none", query, got)
		}
	}
}

func TestSearchTyposOnlyWithoutBetterMatches(t *testing.T) {
	ix := New([]Item{{ID: "paint", Name: "Paint"}, {ID: "print", Name: "Print Management"}})
	if got := ix.Search("paint"); !slices.Equal(got, []string{"paint"}) {
		t.Errorf("Search(paint) = %q, want only the exact match", got)
	}
}

func TestSearchKeepsSubstringMatches(t *testing.T) {
	ix := testIndex()
	if got := ix.Search("hrom"); !slices.Equal(got, []string{"Google Chrome"}) {
		t.Errorf("Search(hrom) = %q, want Google Chrome", got)
	}
}

func TestSearchEmptyIsAlphabetical(t *testing.T) {
	got := New([]Item{{ID: "3", Name: "Zoom"}, {ID: "1", Name: "Árbol"}, {ID: "2", Name: "blender"}}).Search("")
	if want := []string{"1", "2", "3"}; !slices.Equal(got, want) {
		t.Errorf("Search(\"\") = %q, want %q", got, want)
	}
}

func TestSearchIsStable(t *testing.T) {
	ix := testIndex()
	first := ix.Search("s")
	for range 50 {
		if got := ix.Search("s"); !slices.Equal(got, first) {
			t.Fatalf("order changed: %q != %q", got, first)
		}
	}
}

func TestKey(t *testing.T) {
	if a, b := Key("Need for Speed™ Unbound"), Key("need for speed unbound"); a != b {
		t.Errorf("Key mismatch: %q != %q", a, b)
	}
}

func TestSearchPrefersMostUsedAmongEqualMatches(t *testing.T) {
	ix := New([]Item{
		{ID: "vs", Name: "Visual Studio"},
		{ID: "code", Name: "Visual Studio Code", Weight: 3},
		{ID: "chrome", Name: "Google Chrome", Weight: 9},
	})
	tests := []struct {
		query string
		want  []string
	}{
		{"", []string{"chrome", "code", "vs"}},
		{"visual", []string{"code", "vs"}},
		{"visual studio", []string{"vs", "code"}}, // el nombre exacto gana al uso
	}
	for _, tt := range tests {
		if got := ix.Search(tt.query); !slices.Equal(got, tt.want) {
			t.Errorf("Search(%q) = %q, want %q", tt.query, got, tt.want)
		}
	}
}
