package main

import (
	"image/color"
	"os"
	"strings"
	"testing"
)

func TestEnterpriseNavIsFirstClassSurface(t *testing.T) {
	if !contains(navItems, "Enterprise") {
		t.Fatalf("Enterprise nav item missing: %v", navItems)
	}
	if got := displayTitle("Enterprise"); got != "Enterprise Readiness" {
		t.Fatalf("displayTitle(Enterprise) = %q, want Enterprise Readiness", got)
	}
}

func TestEnterpriseRowsCoverCoreReadinessAreas(t *testing.T) {
	rows := enterpriseReadinessRows()
	want := []string{"Identity + policy", "Audit evidence", "Data boundary", "Secrets + access", "Licensing"}
	for _, key := range want {
		if !rowKeyExists(rows, key) {
			t.Fatalf("enterprise readiness rows missing %q: %#v", key, rows)
		}
	}
}

func TestFeatureRecommendationsCoverUniversalUserGaps(t *testing.T) {
	features := featureRecommendations()
	want := []string{
		"Streaming Hermes chat",
		"Guided setup wizard",
		"Run timeline",
		"Permission center",
		"Update center",
		"Cross-platform packaging",
	}
	for _, name := range want {
		if !contains(features, name) {
			t.Fatalf("feature recommendations missing %q: %v", name, features)
		}
	}
}

func TestSetupChecklistRowsCoverFirstRunNeeds(t *testing.T) {
	rows := setupChecklistRows()
	want := []string{"Provider", "Gateway", "MCP", "Skills", "Memory"}
	for _, key := range want {
		if !rowKeyExists(rows, key) {
			t.Fatalf("setup checklist missing %q: %#v", key, rows)
		}
	}
}

func TestPermissionCenterRowsCoverSafeAutonomy(t *testing.T) {
	rows := permissionCenterRows()
	want := []string{"Commands", "Tools", "Providers", "Secrets", "Audit"}
	for _, key := range want {
		if !rowKeyExists(rows, key) {
			t.Fatalf("permission center missing %q: %#v", key, rows)
		}
	}
}

func TestThemeModeLabels(t *testing.T) {
	if got := currentThemeLabel(true); got != "Dark mode" {
		t.Fatalf("dark theme label = %q", got)
	}
	if got := currentThemeLabel(false); got != "Light mode" {
		t.Fatalf("light theme label = %q", got)
	}
}

func TestLightThemeAppliesReadableCorePalette(t *testing.T) {
	applyThemePalette(true)
	defer applyThemePalette(true)

	applyThemePalette(false)

	if bg != themeBackground(false) {
		t.Fatalf("light bg = %#v, want theme background %#v", bg, themeBackground(false))
	}
	assertBrighterThan(t, panelBg, colorNRGBA(40, 40, 40, 255), "light panel background")
	assertDarkerThan(t, textMain, colorNRGBA(80, 80, 80, 255), "light primary text")
	assertDarkerThan(t, textMuted, colorNRGBA(130, 130, 130, 255), "light muted text")
}

func TestDarkThemeRestoresOriginalCorePalette(t *testing.T) {
	applyThemePalette(false)
	applyThemePalette(true)

	if bg != colorNRGBA(6, 8, 13, 255) {
		t.Fatalf("dark bg = %#v", bg)
	}
	if panelBg != colorNRGBA(12, 16, 27, 255) {
		t.Fatalf("dark panelBg = %#v", panelBg)
	}
	if textMain != colorNRGBA(249, 250, 255, 255) {
		t.Fatalf("dark textMain = %#v", textMain)
	}
}

func TestThemePaletteSwitchesCoreSurfacesAndText(t *testing.T) {
	dark := themePalette(true)
	light := themePalette(false)
	if dark.Background == light.Background {
		t.Fatalf("dark and light backgrounds should differ: %#v", dark.Background)
	}
	if dark.Panel == light.Panel {
		t.Fatalf("dark and light panels should differ: %#v", dark.Panel)
	}
	if dark.TextMain == light.TextMain {
		t.Fatalf("dark and light text colors should differ: %#v", dark.TextMain)
	}
	if light.TextMain.R > 80 || light.TextMain.G > 90 || light.TextMain.B > 110 {
		t.Fatalf("light mode needs dark text, got %#v", light.TextMain)
	}
}

func TestNamedThemesCoverEnterpriseCustomizationNeeds(t *testing.T) {
	want := []themeName{themeDark, themeLight, themeMono, themeHighContrast}
	if got := themeCycle(); len(got) != len(want) {
		t.Fatalf("theme cycle length = %d, want %d: %#v", len(got), len(want), got)
	}
	for _, name := range want {
		p := namedThemePalette(name)
		if p.TextMain == p.Background || p.Panel == p.Background {
			t.Fatalf("theme %q has unreadable/flat palette: %#v", name, p)
		}
		if themeLabel(name) == "" {
			t.Fatalf("theme %q has empty user label", name)
		}
	}
}

func TestThemeCycleAdvancesThroughNamedThemes(t *testing.T) {
	if got := nextTheme(themeDark); got != themeLight {
		t.Fatalf("next dark theme = %q", got)
	}
	if got := nextTheme(themeLight); got != themeMono {
		t.Fatalf("next light theme = %q", got)
	}
	if got := nextTheme(themeMono); got != themeHighContrast {
		t.Fatalf("next mono theme = %q", got)
	}
	if got := nextTheme(themeHighContrast); got != themeDark {
		t.Fatalf("next high contrast theme = %q", got)
	}
}

func TestDogfoodHarnessDocumentsControlledPointClickFlow(t *testing.T) {
	body, err := os.ReadFile("../../scripts/dogfood-desktop.sh")
	if err != nil {
		t.Fatalf("dogfood harness missing: %v", err)
	}
	text := string(body)
	want := []string{
		"Xvfb :77",
		"xdotool",
		"scrot",
		"step-01-launch.png",
		"step-02-pincher.png",
		"step-03-chat-typed.png",
		"step-04-send-result.png",
		"hermes dashboard --status",
		"report.json",
		"write_report",
		"checks.jsonl",
		"HERMES_DOGFOOD_OUTPUT_DIR",
		"${XDG_CACHE_HOME:-$HOME/.cache}/hermes/dogfood",
		"\"status\": status",
		"chat_send_result",
	}
	for _, token := range want {
		if !strings.Contains(text, token) {
			t.Fatalf("dogfood harness missing %q", token)
		}
	}
}

func contains(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}

func rowKeyExists(rows [][2]string, key string) bool {
	for _, row := range rows {
		if row[0] == key {
			return true
		}
	}
	return false
}

func assertBrighterThan(t *testing.T, got, floor color.NRGBA, label string) {
	t.Helper()
	if got.R <= floor.R || got.G <= floor.G || got.B <= floor.B {
		t.Fatalf("%s = %#v, want all RGB channels brighter than %#v", label, got, floor)
	}
}

func assertDarkerThan(t *testing.T, got, ceiling color.NRGBA, label string) {
	t.Helper()
	if got.R >= ceiling.R || got.G >= ceiling.G || got.B >= ceiling.B {
		t.Fatalf("%s = %#v, want all RGB channels darker than %#v", label, got, ceiling)
	}
}
