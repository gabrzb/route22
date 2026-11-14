package theme

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseReadsBaseTokensGroupsAndPairs(t *testing.T) {
	th, err := Parse([]byte(`
name = "Dracula-ish"
accent = { dark = "#BD93F9", light = "#6C3FC4" }
muted = "#6272A4"
error = "9"
future = "#123456"

[tab]
unread = "#F1FA8C"
sparkle = "#FFFFFF"

[file]
directory = { light = "default" }

[nothing]
here = "#000"
`))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Color{
		"accent":         {"#BD93F9", "#6C3FC4"},
		"muted":          Same("#6272A4"),
		"error":          Same("9"),
		"tab.unread":     Same("#F1FA8C"),
		"file.directory": {Light: Default},
	}
	if th.Name != "Dracula-ish" || len(th.Colors) != len(want) {
		t.Fatalf("theme = %+v", th)
	}
	for name, c := range want {
		if th.Colors[name] != c {
			t.Fatalf("%s = %+v, want %+v", name, th.Colors[name], c)
		}
	}
}

func TestParseRejectsValuesThatAreNotColors(t *testing.T) {
	for _, doc := range []string{
		`accent = "blue"`,
		`accent = "#12345"`,
		`accent = "256"`,
		`accent = "007"`,
		`accent = 5`,
		`accent = { dark = "#GGGGGG" }`,
		`accent = { other = "#FFFFFF" }`,
		`[tab]` + "\n" + `active = "red"`,
		`accent = "#FFF`,
	} {
		if _, err := Parse([]byte(doc)); err == nil {
			t.Errorf("Parse(%s) should fail", doc)
		}
	}
}

func TestFormatRoundTrips(t *testing.T) {
	original := Theme{Name: `Quote "and" back\slash`, Description: "Calm, with a \"quote\".", Colors: map[string]Color{
		"accent":               {"#BD93F9", "#6C3FC4"},
		"muted":                Same(Default),
		"selection.background": Same("236"),
		"tab.unread":           {Light: "#000"},
		"logo.mark":            {Dark: "#FFF"},
	}}
	text := Format(original)
	parsed, err := Parse(text)
	if err != nil {
		t.Fatalf("%v in\n%s", err, text)
	}
	if parsed.Name != original.Name || parsed.Description != original.Description || len(parsed.Colors) != len(original.Colors) {
		t.Fatalf("parsed %+v from\n%s", parsed, text)
	}
	for name, c := range original.Colors {
		if got := parsed.Colors[name]; got.Value(false) != c.Value(false) || got.Value(true) != c.Value(true) {
			t.Fatalf("%s = %+v, want %+v", name, got, c)
		}
	}
	if !strings.Contains(string(text), "\n[selection]\nbackground = \"236\"\n") {
		t.Fatalf("group tokens should go in their table:\n%s", text)
	}
}

func TestSaveLoadAndRemove(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "themes")
	if themes, problems := Load(dir); themes != nil || problems != nil {
		t.Fatal("a missing folder should have no themes and no problems")
	}

	saved, err := Save(dir, BuiltIn()[1].Clone("My Ocean!"))
	if err != nil || saved.File != "my-ocean.toml" {
		t.Fatalf("Save = %+v, %v", saved, err)
	}
	other, err := Save(dir, BuiltIn()[2].Clone("my ocean?"))
	if err != nil || other.File != "my-ocean-2.toml" {
		t.Fatalf("a second theme with the same stem should get another file: %+v, %v", other, err)
	}
	if _, err := Save(dir, BuiltIn()[1]); err == nil {
		t.Fatal("built-in themes should not be saved")
	}

	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("broken.toml", `accent = "blue"`)
	write("taken.toml", `name = "ocean"`)
	write("unnamed.toml", `accent = "#123456"`)
	write("notes.txt", `not a theme`)

	themes, problems := Load(dir)
	var names []string
	for _, th := range themes {
		names = append(names, th.Name)
	}
	if strings.Join(names, ",") != "My Ocean!,my ocean?,unnamed" || len(problems) != 2 {
		t.Fatalf("themes = %q, problems = %v", names, problems)
	}
	if themes[0].Colors["accent"] != BuiltIn()[1].Colors["accent"] || themes[0].BuiltIn {
		t.Fatalf("the saved colors should load back as the user's: %+v", themes[0])
	}

	renamed := themes[0]
	renamed.Name = "Deep Sea"
	if _, err := Save(dir, renamed); err != nil {
		t.Fatal(err)
	}
	if err := Remove(dir, other); err != nil {
		t.Fatal(err)
	}
	if err := Remove(dir, BuiltIn()[0]); err == nil {
		t.Fatal("built-in themes should not be removed")
	}
	themes, _ = Load(dir)
	if len(themes) != 2 || themes[0].Name != "Deep Sea" || themes[0].File != "my-ocean.toml" {
		t.Fatalf("a rename should keep the file and a removal delete it: %+v", themes)
	}
}

func TestValidName(t *testing.T) {
	for _, name := range []string{"", " padded", "a/b", `a\b`, "tab\there", strings.Repeat("x", 41)} {
		if ValidName(name) == nil {
			t.Errorf("%q should not be a valid name", name)
		}
	}
	for _, name := range []string{"Dracula", "Solarized — dark", "Âmbar 2"} {
		if err := ValidName(name); err != nil {
			t.Errorf("%q: %v", name, err)
		}
	}
}
