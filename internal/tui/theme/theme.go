// Package theme holds the color themes and the styles built from them.
package theme

import (
	"image/color"
	"maps"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Palette holds a theme's colors, resolved for the terminal's background. A
// nil color keeps the terminal's own.
type Palette struct {
	Text, Muted, Accent, Error color.Color

	Border, BorderFocused color.Color

	Selection, SelectionBackground color.Color

	Connected, Connecting, Disconnected, Success color.Color

	TabActive, TabInactive, TabUnread color.Color

	Button, ButtonDanger color.Color

	FileDirectory, FileSpecial color.Color

	LogoMark, LogoShadow color.Color
}

// Default is the value of a color that keeps the terminal's own.
const Default = "default"

// Color is a token's value on dark and on light terminals: "#RRGGBB", "#RGB",
// an ANSI index from 0 to 255 or Default. An empty Color is unset, so the
// token inherits. A Color with only one of the two uses it on both.
type Color struct{ Dark, Light string }

// Same is a Color with one value for both backgrounds.
func Same(value string) Color { return Color{value, value} }

func (c Color) IsSet() bool { return c.Dark != "" || c.Light != "" }

// Value is the color's value on a light or dark terminal.
func (c Color) Value(light bool) string {
	if light && c.Light != "" {
		return c.Light
	}
	if c.Dark != "" {
		return c.Dark
	}
	return c.Light
}

type Theme struct {
	Name   string
	Colors map[string]Color // by token name
	// BuiltIn themes ship with the app and cannot be changed or deleted.
	BuiltIn bool
	// File is the name of the user's theme file in the themes folder, or ""
	// for a theme not saved yet.
	File string
}

// FollowsBackground reports whether the theme's colors change with the
// terminal's background, so the app needs to know whether it is light.
func (t Theme) FollowsBackground() bool { return t.Palette(true) != t.Palette(false) }

// Palette resolves the theme's tokens for a light or dark terminal: a token
// without a value takes its parent's color.
func (t Theme) Palette(lightTerminal bool) Palette {
	var p Palette
	for _, token := range Tokens {
		var c color.Color
		if own := t.Colors[token.Name]; own.IsSet() {
			c = parse(own.Value(lightTerminal))
		} else if token.Parent != "" {
			c = *find(token.Parent).field(&p)
		} else {
			c = parse(token.Fallback.Value(lightTerminal))
		}
		*token.field(&p) = c
	}
	return p
}

// Inherited reports where an unset token's color comes from: the name of the
// nearest ancestor the theme sets, or "" when it comes from a fallback.
func (t Theme) Inherited(name string) string {
	for token := find(name); token != nil && token.Parent != ""; token = find(token.Parent) {
		if t.Colors[token.Parent].IsSet() {
			return token.Parent
		}
	}
	return ""
}

// Clone returns a copy of the theme named name, sharing no map with it. The
// copy is never built in and has no file yet.
func (t Theme) Clone(name string) Theme {
	colors := maps.Clone(t.Colors)
	if colors == nil {
		colors = map[string]Color{}
	}
	return Theme{Name: name, Colors: colors}
}

// parse turns a valid value into a color: nil for Default or an empty value.
func parse(value string) color.Color {
	if value == "" || value == Default {
		return nil
	}
	return lipgloss.Color(value)
}

// builtIn lists the themes that ship with the app, in the order the manager
// shows them before the user's own. It is unexported so no other package can
// change it.
var builtIn = []Theme{
	{Name: "No theme", Colors: map[string]Color{"muted": Same(Default), "error": Same("1")}},
	{Name: "Ocean", Colors: map[string]Color{"accent": {"#70DFDC", "#09615D"}}},
	{Name: "Amber", Colors: map[string]Color{"accent": {"#FFD184", "#805000"}}},
	{Name: "Light", Colors: map[string]Color{"accent": {"#8BCCFF", "#074775"}}},
}

// legacyNames maps the Portuguese names that earlier versions saved.
var legacyNames = map[string]string{"Sem tema": "No theme", "Oceano": "Ocean", "Âmbar": "Amber", "Claro": "Light"}

// BuiltIn returns copies of the themes that ship with the app. The first is
// the default.
func BuiltIn() []Theme {
	themes := make([]Theme, len(builtIn))
	for i, t := range builtIn {
		themes[i] = t.Clone(t.Name)
		themes[i].BuiltIn = true
	}
	return themes
}

// CurrentName maps a theme name saved by an earlier version to its current one.
func CurrentName(name string) string {
	if current, ok := legacyNames[name]; ok {
		return current
	}
	return name
}

// Style returns a style with the color as foreground, or a plain style for nil.
func Style(c color.Color) lipgloss.Style {
	style := lipgloss.NewStyle()
	if c != nil {
		style = style.Foreground(c)
	}
	return style
}

func InputStyles(p Palette) textinput.Styles {
	text := Style(p.Text)
	placeholder := Style(p.Muted).Faint(true)
	prompt := Style(p.Accent).Bold(true)
	return textinput.Styles{
		Focused: textinput.StyleState{Text: text, Placeholder: placeholder, Prompt: prompt},
		Blurred: textinput.StyleState{Text: text, Placeholder: placeholder, Prompt: prompt},
		Cursor:  textinput.CursorStyle{Shape: tea.CursorBlock},
	}
}
