package tui

// Key string constants used in Update matching (tea.KeyMsg.String()).
// Section 8 keybind table from BUILD_PLAN.md.
const (
	keyEnter       = "enter"
	keyShiftEnter  = "shift+enter"
	keyTab         = "tab"
	keyCtrlW       = "ctrl+w" // toggle web search (overrides readline word-delete intentionally)
	keyCtrlC       = "ctrl+c" // cancel stream; second press quits
	keyCtrlD       = "ctrl+d" // quit
	keyCtrlL       = "ctrl+l" // clear screen (keeps history)
	keyCtrlN       = "ctrl+n" // new session
	keyCtrlR       = "ctrl+r" // load previous session
	keyCtrlK       = "ctrl+k" // command palette
	keyPgUp        = "pgup"
	keyPgDown      = "pgdown"
	keyEsc         = "esc"
)
