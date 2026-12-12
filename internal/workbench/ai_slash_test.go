package workbench

import "testing"

func TestSlashCommands(t *testing.T) {
	for _, s := range []string{"/etc/", "/usage.log", "/usage x", "x /usage", "/usage\n"} {
		if len(matchAICommands(s, false)) != 0 {
			t.Fatal(s)
		}
	}
	if len(matchAICommands("/u", false)) != 1 || len(matchAICommands("/", true)) != 0 {
		t.Fatal("filter")
	}
}
func TestUsagePanel(t *testing.T) {
	if usagePercent(41024, 128000) != 32 || usagePercent(1, 0) != -1 {
		t.Fatal("ratio")
	}
}
