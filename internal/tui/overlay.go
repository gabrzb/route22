package tui

// overlayKind is a screen open over the session screen. Help, the preview and
// the theme manager and editor and the saved servers replace the main pane; the form opens as a dialog over it.
type overlayKind int

const (
	noOverlay overlayKind = iota
	profilesOverlay
	snippetsOverlay
	tunnelsOverlay
	knownHostsOverlay
	previewOverlay
	themeEditorOverlay
	themesOverlay
	formOverlay
	helpOverlay
)

// overlayOrder stacks the overlays from top to bottom. It is the only place
// that decides which open overlay draws on top and receives input.
var overlayOrder = [...]overlayKind{helpOverlay, formOverlay, snippetsOverlay, tunnelsOverlay, previewOverlay, themeEditorOverlay, themesOverlay, profilesOverlay, knownHostsOverlay}

func (m *Model) overlayOpen(o overlayKind) bool {
	switch o {
	case helpOverlay:
		return m.help != nil
	case formOverlay:
		return m.form != nil
	case previewOverlay:
		return m.preview != nil
	case themeEditorOverlay:
		return m.themeEditor != nil
	case themesOverlay:
		return m.themeManager != nil
	case profilesOverlay:
		return m.showProfiles
	case snippetsOverlay:
		return m.snippets != nil
	case tunnelsOverlay:
		return m.tunnelList != nil
	case knownHostsOverlay:
		return m.knownHosts != nil
	}
	return false
}

// overlayBelow returns the open overlay under o, or the topmost one for noOverlay.
func (m *Model) overlayBelow(o overlayKind) overlayKind {
	found := o == noOverlay
	for _, candidate := range overlayOrder {
		if found && m.overlayOpen(candidate) {
			return candidate
		}
		found = found || candidate == o
	}
	return noOverlay
}

// topOverlay is the overlay that draws on top and receives input.
func (m *Model) topOverlay() overlayKind { return m.overlayBelow(noOverlay) }

func (m *Model) hasOverlay() bool { return m.topOverlay() != noOverlay }

// paneOverlay is the topmost overlay drawn in the main pane, under any dialog.
func (m *Model) paneOverlay() overlayKind {
	o := m.topOverlay()
	if o == formOverlay {
		o = m.overlayBelow(o)
	}
	return o
}
