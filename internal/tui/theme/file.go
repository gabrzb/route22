package theme

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/BurntSushi/toml"
)

// Ext is the extension of theme files.
const Ext = ".toml"

// nameLimit is the most runes a theme name may have.
const nameLimit = 40

// maxFileSize is the largest theme file read, far above what the tokens need.
const maxFileSize = 64 << 10

var hexColor = regexp.MustCompile(`^#([0-9A-Fa-f]{3}|[0-9A-Fa-f]{6})$`)

// ValidValue reports why value is not a color a theme may use, or nil.
func ValidValue(value string) error {
	if value == Default || hexColor.MatchString(value) {
		return nil
	}
	if n, err := strconv.Atoi(value); err == nil && n >= 0 && n <= 255 && value == strconv.Itoa(n) {
		return nil
	}
	return fmt.Errorf("%q is not a color: use #RRGGBB, #RGB, an ANSI index from 0 to 255 or %s", value, Default)
}

// ValidName reports why name cannot name a theme, or nil.
func ValidName(name string) error {
	switch {
	case strings.TrimSpace(name) != name || name == "":
		return errors.New("the name cannot be blank or start or end with spaces")
	case utf8.RuneCountInString(name) > nameLimit:
		return fmt.Errorf("the name can have at most %d characters", nameLimit)
	case strings.ContainsAny(name, `/\`) || strings.ContainsFunc(name, unicode.IsControl):
		return errors.New("the name cannot have slashes or control characters")
	}
	return nil
}

// groupKey is the TOML table of a token group: the part before the dot.
func groupKey(token string) (table, key string) {
	if table, key, ok := strings.Cut(token, "."); ok {
		return table, key
	}
	return "", token
}

// Parse reads a theme from TOML. Keys that name no token are ignored, so a
// theme written by a newer version still opens; a value that is not a color
// is an error.
func Parse(data []byte) (Theme, error) {
	var raw map[string]any
	if _, err := toml.Decode(string(data), &raw); err != nil {
		return Theme{}, err
	}
	t := Theme{Colors: map[string]Color{}}
	if name, ok := raw["name"].(string); ok {
		t.Name = name
	}
	if description, ok := raw["description"].(string); ok {
		// One line: control characters, newlines included, become spaces.
		t.Description = strings.Join(strings.FieldsFunc(description, unicode.IsControl), " ")
	}
	for _, token := range Tokens {
		table, key := groupKey(token.Name)
		values := raw
		if table != "" {
			values, _ = raw[table].(map[string]any)
		}
		value, ok := values[key]
		if !ok {
			continue
		}
		c, err := parseColor(value)
		if err != nil {
			return Theme{}, fmt.Errorf("%s: %w", token.Name, err)
		}
		t.Colors[token.Name] = c
	}
	return t, nil
}

func parseColor(value any) (Color, error) {
	var c Color
	switch v := value.(type) {
	case string:
		c = Same(v)
	case map[string]any:
		dark, darkOK := v["dark"].(string)
		light, lightOK := v["light"].(string)
		if !darkOK && !lightOK {
			return c, errors.New("set dark, light or both")
		}
		c = Color{dark, light}
	default:
		return c, errors.New("use a color or { dark = ..., light = ... }")
	}
	for _, value := range []string{c.Dark, c.Light} {
		if value != "" {
			if err := ValidValue(value); err != nil {
				return c, err
			}
		}
	}
	return c, nil
}

// Format writes the theme as TOML: the name and base tokens first, then a
// table for each group, in the order of Tokens.
func Format(t Theme) []byte {
	var b strings.Builder
	b.WriteString("name = " + quote(t.Name) + "\n")
	if t.Description != "" {
		b.WriteString("description = " + quote(t.Description) + "\n")
	}
	table := ""
	for _, token := range Tokens {
		c := t.Colors[token.Name]
		if !c.IsSet() {
			continue
		}
		group, key := groupKey(token.Name)
		if group != table {
			b.WriteString("\n[" + group + "]\n")
			table = group
		}
		b.WriteString(key + " = " + formatColor(c) + "\n")
	}
	return []byte(b.String())
}

func formatColor(c Color) string {
	switch {
	case c.Dark == c.Light, c.Light == "":
		return quote(c.Dark)
	case c.Dark == "":
		return "{ light = " + quote(c.Light) + " }"
	}
	return "{ dark = " + quote(c.Dark) + ", light = " + quote(c.Light) + " }"
}

// quote writes a TOML basic string. Names and values have no control
// characters, so only quotes and backslashes need escaping.
func quote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// fileStem makes a file name from a theme name: lowercase letters, digits and
// dashes, or "theme" when nothing is left.
func fileStem(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		if r < utf8.RuneSelf && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	if stem := strings.TrimSuffix(b.String(), "-"); stem != "" {
		return stem
	}
	return "theme"
}

// Load reads the theme files in dir, sorted by name. A missing folder has no
// themes. Files that cannot be read, are not valid or repeat a name already
// taken, by another file or by a built-in theme, are left out and reported.
func Load(dir string) ([]Theme, []error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, []error{err}
	}
	var themes []Theme
	var problems []error
	taken := map[string]bool{}
	for _, t := range builtIn {
		taken[strings.ToLower(t.Name)] = true
	}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != Ext {
			continue
		}
		t, err := loadFile(filepath.Join(dir, entry.Name()))
		if err == nil && taken[strings.ToLower(t.Name)] {
			err = fmt.Errorf("the name %q is already in use", t.Name)
		}
		if err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", entry.Name(), err))
			continue
		}
		t.File = entry.Name()
		taken[strings.ToLower(t.Name)] = true
		themes = append(themes, t)
	}
	slices.SortFunc(themes, func(a, b Theme) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return themes, problems
}

func loadFile(path string) (Theme, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return Theme{}, err
	}
	if !info.Mode().IsRegular() {
		return Theme{}, errors.New("not a regular file")
	}
	if info.Size() > maxFileSize {
		return Theme{}, errors.New("file too large")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Theme{}, err
	}
	t, err := Parse(data)
	if err != nil {
		return Theme{}, err
	}
	if t.Name == "" {
		t.Name = strings.TrimSuffix(filepath.Base(path), Ext)
	}
	if err := ValidName(t.Name); err != nil {
		return Theme{}, err
	}
	return t, nil
}

// Save writes the theme to its file in dir, creating the folder when needed,
// and returns it with File set. A theme without a file gets a new one named
// after it. The file is replaced at once, so a failed write keeps the old one.
func Save(dir string, t Theme) (Theme, error) {
	if t.BuiltIn {
		return t, errors.New("built-in themes cannot be changed")
	}
	if err := ValidName(t.Name); err != nil {
		return t, err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return t, err
	}
	if t.File == "" {
		t.File = freeFile(dir, fileStem(t.Name))
	}
	tmp, err := os.CreateTemp(dir, ".theme-*")
	if err != nil {
		return t, err
	}
	defer os.Remove(tmp.Name()) // after the rename there is nothing left to remove
	if _, err := tmp.Write(Format(t)); err != nil {
		tmp.Close()
		return t, err
	}
	if err := tmp.Close(); err != nil {
		return t, err
	}
	return t, os.Rename(tmp.Name(), filepath.Join(dir, t.File))
}

// freeFile returns stem.toml, or stem-2.toml and so on when it is taken.
func freeFile(dir, stem string) string {
	name := stem + Ext
	for n := 2; ; n++ {
		if _, err := os.Lstat(filepath.Join(dir, name)); errors.Is(err, os.ErrNotExist) {
			return name
		}
		name = stem + "-" + strconv.Itoa(n) + Ext
	}
}

// Remove deletes the theme's file from dir.
func Remove(dir string, t Theme) error {
	if t.BuiltIn || t.File == "" {
		return errors.New("only your own themes can be deleted")
	}
	return os.Remove(filepath.Join(dir, t.File))
}
