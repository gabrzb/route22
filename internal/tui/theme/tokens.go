package theme

import "image/color"

// Token is a named color of the interface. A token a theme leaves unset takes
// its Parent's color, or its Fallback when it has no parent. Names are either a
// single word, for the base tokens, or group.key.
type Token struct {
	Name, Group, Parent string
	Fallback            Color
	field               func(*Palette) *color.Color
}

// Groups lists the token groups in the order the editor shows them.
var Groups = []string{"Base", "Borders", "Selection", "Status", "Tabs", "Buttons", "Files", "Logo"}

// Tokens lists every token, parents before the tokens that inherit from them.
var Tokens = []Token{
	{Name: "text", Group: "Base", field: func(p *Palette) *color.Color { return &p.Text }},
	{Name: "muted", Group: "Base", Fallback: Color{"#7F8E96", "#525D66"}, field: func(p *Palette) *color.Color { return &p.Muted }},
	{Name: "accent", Group: "Base", field: func(p *Palette) *color.Color { return &p.Accent }},
	{Name: "error", Group: "Base", Fallback: Color{"#FFA6A6", "#991F30"}, field: func(p *Palette) *color.Color { return &p.Error }},

	{Name: "border.normal", Group: "Borders", Parent: "muted", field: func(p *Palette) *color.Color { return &p.Border }},
	{Name: "border.focused", Group: "Borders", Parent: "accent", field: func(p *Palette) *color.Color { return &p.BorderFocused }},

	{Name: "selection.text", Group: "Selection", Parent: "accent", field: func(p *Palette) *color.Color { return &p.Selection }},
	{Name: "selection.background", Group: "Selection", field: func(p *Palette) *color.Color { return &p.SelectionBackground }},

	{Name: "status.connected", Group: "Status", Parent: "text", field: func(p *Palette) *color.Color { return &p.Connected }},
	{Name: "status.connecting", Group: "Status", Parent: "text", field: func(p *Palette) *color.Color { return &p.Connecting }},
	{Name: "status.disconnected", Group: "Status", Parent: "text", field: func(p *Palette) *color.Color { return &p.Disconnected }},
	{Name: "status.success", Group: "Status", Parent: "accent", field: func(p *Palette) *color.Color { return &p.Success }},

	{Name: "tab.active", Group: "Tabs", Parent: "border.focused", field: func(p *Palette) *color.Color { return &p.TabActive }},
	{Name: "tab.inactive", Group: "Tabs", Parent: "muted", field: func(p *Palette) *color.Color { return &p.TabInactive }},
	{Name: "tab.unread", Group: "Tabs", Parent: "accent", field: func(p *Palette) *color.Color { return &p.TabUnread }},

	{Name: "button.normal", Group: "Buttons", Parent: "accent", field: func(p *Palette) *color.Color { return &p.Button }},
	{Name: "button.danger", Group: "Buttons", Parent: "error", field: func(p *Palette) *color.Color { return &p.ButtonDanger }},

	{Name: "file.directory", Group: "Files", Parent: "text", field: func(p *Palette) *color.Color { return &p.FileDirectory }},
	{Name: "file.special", Group: "Files", Parent: "text", field: func(p *Palette) *color.Color { return &p.FileSpecial }},

	{Name: "logo.mark", Group: "Logo", Parent: "accent", field: func(p *Palette) *color.Color { return &p.LogoMark }},
	{Name: "logo.shadow", Group: "Logo", Parent: "muted", field: func(p *Palette) *color.Color { return &p.LogoShadow }},
}

func find(name string) *Token {
	for i := range Tokens {
		if Tokens[i].Name == name {
			return &Tokens[i]
		}
	}
	return nil
}

// Find returns the token with the given name.
func Find(name string) (Token, bool) {
	if t := find(name); t != nil {
		return *t, true
	}
	return Token{}, false
}

// Get returns the palette's color for the named token, or nil for a name
// that is not a token.
func (p Palette) Get(name string) color.Color {
	if t := find(name); t != nil {
		return *t.field(&p)
	}
	return nil
}
