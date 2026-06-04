package main

import "testing"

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
