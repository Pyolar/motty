package workbench

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"strings"
)

var aiCommands = []string{"/compact", "/usage"}

func matchAICommands(value string, composing bool) []string {
	if composing || !strings.HasPrefix(value, "/") {
		return nil
	}
	var out []string
	for _, name := range aiCommands {
		if strings.HasPrefix(name, value) {
			out = append(out, name)
		}
	}
	return out
}
func (a *aiState) commands() []string {
	_, ime := a.input.Composition()
	v := a.input.String()
	if a.meter.dismissed == v {
		return nil
	}
	return matchAICommands(v, ime)
}
func (s *State) commandKey(k gfx.Key) bool {
	a := &s.ai
	list := a.commands()
	if len(list) == 0 {
		return false
	}
	i := a.meter.selected % len(list)
	if k == gfx.KeyUp || k == gfx.KeyDown {
		a.meter.navigated = true
	}
	switch k {
	case gfx.KeyEscape:
		a.meter.dismissed = a.input.String()
	case gfx.KeyDown:
		a.meter.selected = (i + 1) % len(list)
	case gfx.KeyUp:
		a.meter.selected = (i + len(list) - 1) % len(list)
	case gfx.KeyTab:
		a.input = text.Editor{}
		a.input.Insert(list[i])
		a.meter.selected = 0
	case gfx.KeyEnter:
		if a.input.String() != list[i] && !a.meter.navigated {
			return s.commandKey(gfx.KeyTab)
		}
		s.runCommand(list[i])
	default:
		return false
	}
	return true
}
func (s *State) runCommand(name string) {
	a := &s.ai
	a.input = text.Editor{}
	a.meter.selected = 0
	a.meter.dismissed = ""
	a.meter.navigated = false
	switch name {
	case "/compact":
		s.requestAICompact()
	case "/usage":
		a.meter.open = true
	}
}
func (s *State) declareCommands() {
	a := &s.ai
	list := a.commands()
	if len(list) == 0 {
		return
	}
	ui.Column().FillWidth().Pad(4).Border(1, s.pal.line).Background(s.pal.surface).Radius(radius.popup).Children(func() {
		for i, name := range list {
			bg := s.pal.surface
			if i == a.meter.selected%len(list) {
				bg = s.pal.surfaceHot
			}
			id := hitAICommands.At(i)
			ui.Row().FillWidth().Height(32).Items(ui.Center).Gap(12).PadX(8).Radius(radius.item).Background(bg).HitWith(id, name, gfx.HitOptions{Role: gfx.RoleButton, SkipTab: true}).Children(func() {
				ui.Text(name).Color(s.pal.text)
				desc := s.messages.AISettings.UsageCommand
				if name == "/compact" {
					desc = s.compactText(0)
				}
				ui.Text(desc).Color(s.pal.muted).Ellipsis()
			})
		}
	})
}
