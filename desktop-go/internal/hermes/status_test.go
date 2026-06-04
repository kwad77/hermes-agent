package hermes

import (
	"context"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
)

type fakeRunner struct {
	outputs map[string]string
	errs    map[string]error
}

func (f fakeRunner) LookPath(file string) (string, error) {
	if file == "missing" {
		return "", errors.New("missing")
	}
	return "/usr/local/bin/" + file, nil
}
func (f fakeRunner) Env(key string) string {
	if key == "HERMES_HOME" {
		return "/tmp/hermes-home"
	}
	return ""
}
func (f fakeRunner) UserHomeDir() (string, error) { return "/home/tester", nil }
func (f fakeRunner) Run(_ context.Context, name string, args ...string) (string, error) {
	key := name + " " + strings.Join(args, " ")
	return f.outputs[key], f.errs[key]
}

func TestRefreshParsesHermesStatus(t *testing.T) {
	fr := fakeRunner{outputs: map[string]string{
		"/usr/local/bin/hermes --version": "Hermes Agent v0.test\nProject: /repo/hermes-agent\nPython: 3.11.0",
		"/usr/local/bin/hermes status --all": strings.Join([]string{
			"◆ Environment",
			"  Project:      /repo/hermes-agent",
			"  Python:       3.11.15",
			"  Model:        gpt-5.5",
			"  Provider:     OpenAI Codex",
			"◆ Gateway Service",
			"  Status:       ✓ running",
			"  Manager:      systemd (user)",
			"  PID(s):       1234",
			"◆ Scheduled Jobs",
			"  Jobs:         1 active, 1 total",
			"◆ Sessions",
			"  Active:       38 session(s)",
		}, "\n"),
		"/usr/local/bin/hermes mcp list": strings.Join([]string{
			"MCP Servers:",
			"Name     Transport                    Tools  Status",
			"pincher  uvx mcp-compressor -c all    all    ✓ enabled",
			"github   /home/tester/bin/github-mcp  all    ✓ enabled",
			"fetch    uvx mcp-compressor -c all    all    ✓ enabled",
		}, "\n"),
		"/usr/local/bin/hermes dashboard --status": "No hermes dashboard processes running.",
	}, errs: map[string]error{}}

	s := Refresh(context.Background(), fr)
	want := map[string]string{
		"HermesPath":     "/usr/local/bin/hermes",
		"HermesHome":     "/tmp/hermes-home",
		"Project":        "/repo/hermes-agent",
		"Python":         "3.11.15",
		"Model":          "gpt-5.5",
		"Provider":       "OpenAI Codex",
		"GatewayStatus":  "✓ running",
		"GatewayManager": "systemd (user)",
		"GatewayPIDs":    "1234",
		"ScheduledJobs":  "1 active, 1 total",
		"ActiveSessions": "38 session(s)",
	}
	got := map[string]string{
		"HermesPath":     s.HermesPath,
		"HermesHome":     s.HermesHome,
		"Project":        s.Project,
		"Python":         s.Python,
		"Model":          s.Model,
		"Provider":       s.Provider,
		"GatewayStatus":  s.GatewayStatus,
		"GatewayManager": s.GatewayManager,
		"GatewayPIDs":    s.GatewayPIDs,
		"ScheduledJobs":  s.ScheduledJobs,
		"ActiveSessions": s.ActiveSessions,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parsed snapshot mismatch\ngot:  %#v\nwant: %#v", got, want)
	}
	if !strings.Contains(s.MCPList, "mcp-compressor") {
		t.Fatalf("expected mcp list to be captured, got %q", s.MCPList)
	}
	if s.MCPServers != 3 || s.MCPCompressed != 2 {
		t.Fatalf("expected mixed MCP compression counts, got servers=%d compressed=%d", s.MCPServers, s.MCPCompressed)
	}
	if s.MCPCompression != "all" {
		t.Fatalf("expected compression level all, got %q", s.MCPCompression)
	}
	if s.MCPToolSurface != "Mixed compressed/direct MCP surface" {
		t.Fatalf("expected mixed MCP surface, got %q", s.MCPToolSurface)
	}
	if s.MCPBaselineTokens != 5400 || s.MCPCompressedTokens != 2800 || s.MCPTokensSaved != 2600 {
		t.Fatalf("expected MCP savings math baseline=5400 compressed=2800 saved=2600, got baseline=%d compressed=%d saved=%d", s.MCPBaselineTokens, s.MCPCompressedTokens, s.MCPTokensSaved)
	}
	if s.MCPSavingsPct < 48.1 || s.MCPSavingsPct > 48.2 {
		t.Fatalf("expected savings pct around 48.15, got %.2f", s.MCPSavingsPct)
	}
	if s.MCPSavingsMethod != "estimated_tool_schema_tokens" || !strings.Contains(s.MCPSavingsFormula, "baseline=enabled_servers*1800") {
		t.Fatalf("expected explicit MCP savings formula/method, got method=%q formula=%q", s.MCPSavingsMethod, s.MCPSavingsFormula)
	}
	if s.OS == "" || s.Arch == "" {
		t.Fatalf("expected runtime platform, got os=%q arch=%q", s.OS, s.Arch)
	}
}

func TestParseMCPListDetectsFullyCompressedSurface(t *testing.T) {
	s := Snapshot{}
	parseMCPList(strings.Join([]string{
		"MCP Servers:",
		"pincher uvx mcp-compressor --compression=minimal all ✓ enabled",
		"fetch uvx mcp-compressor -c=all all ✓ enabled",
	}, "\n"), &s)
	if s.MCPServers != 2 || s.MCPCompressed != 2 {
		t.Fatalf("expected fully compressed counts, got servers=%d compressed=%d", s.MCPServers, s.MCPCompressed)
	}
	if !strings.Contains(s.MCPCompression, "minimal") || !strings.Contains(s.MCPCompression, "all") {
		t.Fatalf("expected both compression levels, got %q", s.MCPCompression)
	}
	if s.MCPToolSurface != "Fully compressed MCP surface" {
		t.Fatalf("expected fully compressed surface, got %q", s.MCPToolSurface)
	}
	if s.MCPBaselineTokens != 3600 || s.MCPCompressedTokens != 1000 || s.MCPTokensSaved != 2600 {
		t.Fatalf("expected full compression savings math baseline=3600 compressed=1000 saved=2600, got baseline=%d compressed=%d saved=%d", s.MCPBaselineTokens, s.MCPCompressedTokens, s.MCPTokensSaved)
	}
}

func TestRefreshRecordsMissingHermes(t *testing.T) {
	r := fakeMissingRunner{}
	s := Refresh(context.Background(), r)
	if len(s.Errors) == 0 || !strings.Contains(s.Errors[0], "hermes not found") {
		t.Fatalf("expected missing hermes error, got %#v", s.Errors)
	}
}

type fakeMissingRunner struct{}

func (fakeMissingRunner) LookPath(string) (string, error) { return "", os.ErrNotExist }
func (fakeMissingRunner) Run(context.Context, string, ...string) (string, error) {
	return "", nil
}
func (fakeMissingRunner) Env(string) string            { return "" }
func (fakeMissingRunner) UserHomeDir() (string, error) { return "/home/tester", nil }
