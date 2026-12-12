package workbench

import (
	"github.com/vivaui/viva/gfx"
	"motty/internal/ai/store"
	"strings"
	"testing"
)

func TestAIContextControls(t *testing.T) {
	s, _ := panelState(t, nil)
	withModel(t, s)
	if e := s.ai.store.SaveModels("p", []store.Model{{ProviderID: "p", Name: "gpt-x", Enabled: true}}); e != nil {
		t.Fatal(e)
	}
	s.reloadAI()
	s.ai.open = true
	s.ai.input.Insert("/")
	canvas, labels := paintAt(s, panelWide)
	if _, ok := canvas.HitBounds(hitAIUsage); !ok {
		t.Fatal("missing usage ring")
	}
	if !hasText(labels, "/compact") || !hasText(labels, "/usage") {
		t.Fatalf("menu missing %q", labels)
	}
	s.aiPanelKeyGesture(gfx.KeyEvent{Target: hitAIInput, Key: gfx.KeyEnter, Modifiers: gfx.ModifierShift})
	if s.ai.input.String() != "/\n" {
		t.Fatalf("shift enter %q", s.ai.input.String())
	}
	s.runCommand("/usage")
	_, labels = paintAt(s, panelWide)
	if !hasText(labels, s.messages.AISettings.UsageCommand) {
		t.Fatalf("missing usage panel: %q", labels)
	}
	s.ai.meter.open = false
	s.ai.open = false
	s.ai.cfg.selected = "p"
	s.activeSection = sectionSettings
	s.selectSettingsCategory(settingsAssistant)
	s.Click(hitAISetModelReasoning.At(0))
	clickSettingsChoice(t, s, strings.Split(s.messages.AISettings.ContextTabs, "|")[1])
	if s.ai.cfg.limits.tab != 1 {
		t.Fatal("context tab did not open")
	}
	canvas, _ = paintedSettings(s)
	if _, ok := canvas.HitBounds(hitAIModelLimit.At(0)); !ok {
		t.Fatal("missing context field")
	}
}
