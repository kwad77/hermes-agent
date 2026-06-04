package hermes

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// Snapshot is the desktop app's read-only view of an existing Hermes install.
// It intentionally shells out to the installed hermes binary instead of importing
// Python internals, which keeps the desktop app platform-agnostic and usable for
// arbitrary installed Hermes profiles.
type Snapshot struct {
	GeneratedAt         time.Time
	OS                  string
	Arch                string
	HermesPath          string
	HermesHome          string
	Home                string
	Version             string
	Project             string
	Python              string
	Model               string
	Provider            string
	GatewayStatus       string
	GatewayManager      string
	GatewayPIDs         string
	ScheduledJobs       string
	ActiveSessions      string
	MCPList             string
	MCPServers          int
	MCPCompressed       int
	MCPCompression      string
	MCPToolSurface      string
	MCPBaselineTokens   int
	MCPCompressedTokens int
	MCPTokensSaved      int
	MCPSavingsPct       float64
	MCPSavingsFormula   string
	MCPSavingsMethod    string
	DashboardStatus     string
	StatusOutput        string
	Errors              []string
}

const (
	estimatedDirectMCPServerTokens     = 1800
	estimatedCompressedMCPServerTokens = 500
)

// Runner executes Hermes CLI commands. Tests use a fake runner.
type Runner interface {
	LookPath(file string) (string, error)
	Run(ctx context.Context, name string, args ...string) (string, error)
	Env(key string) string
	UserHomeDir() (string, error)
}

type ExecRunner struct{}

func (ExecRunner) LookPath(file string) (string, error) { return exec.LookPath(file) }
func (ExecRunner) Env(key string) string                { return os.Getenv(key) }
func (ExecRunner) UserHomeDir() (string, error)         { return os.UserHomeDir() }

func (ExecRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func Refresh(ctx context.Context, r Runner) Snapshot {
	if r == nil {
		r = ExecRunner{}
	}
	s := Snapshot{
		GeneratedAt: time.Now(),
		OS:          runtime.GOOS,
		Arch:        runtime.GOARCH,
		HermesHome:  r.Env("HERMES_HOME"),
	}
	if home, err := r.UserHomeDir(); err == nil {
		s.Home = home
		if s.HermesHome == "" {
			s.HermesHome = home + string(os.PathSeparator) + ".hermes"
		}
	}
	path, err := r.LookPath("hermes")
	if err != nil {
		s.Errors = append(s.Errors, "hermes not found on PATH: "+err.Error())
		return s
	}
	s.HermesPath = path

	s.Version = runOrRecord(ctx, r, &s, path, "--version")
	status := runOrRecord(ctx, r, &s, path, "status", "--all")
	s.StatusOutput = status
	parseStatus(status, &s)
	s.MCPList = runOrRecord(ctx, r, &s, path, "mcp", "list")
	parseMCPList(s.MCPList, &s)
	s.DashboardStatus = runOrRecord(ctx, r, &s, path, "dashboard", "--status")
	return s
}

func runOrRecord(parent context.Context, r Runner, s *Snapshot, name string, args ...string) string {
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()
	out, err := r.Run(ctx, name, args...)
	if err != nil {
		msg := strings.Join(append([]string{name}, args...), " ") + ": " + err.Error()
		if out != "" {
			msg += "\n" + out
		}
		s.Errors = append(s.Errors, msg)
	}
	return out
}

func parseStatus(out string, s *Snapshot) {
	for _, line := range strings.Split(out, "\n") {
		plain := stripBox(strings.TrimSpace(line))
		if plain == "" {
			continue
		}
		key, val, ok := strings.Cut(plain, ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		switch key {
		case "Project":
			s.Project = val
		case "Python":
			s.Python = val
		case "Model":
			s.Model = val
		case "Provider":
			s.Provider = val
		case "Status":
			s.GatewayStatus = val
		case "Manager":
			s.GatewayManager = val
		case "PID(s)":
			s.GatewayPIDs = val
		case "Jobs":
			s.ScheduledJobs = val
		case "Active":
			s.ActiveSessions = val
		}
	}
}

func stripBox(s string) string {
	return strings.Trim(s, "│─┌┐└┘ ")
}

func parseMCPList(out string, s *Snapshot) {
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimSpace(stripBox(raw))
		if line == "" || strings.HasPrefix(line, "MCP Servers") || strings.HasPrefix(line, "Name ") || strings.HasPrefix(line, "─") {
			continue
		}
		if !strings.Contains(line, "✓") && !strings.Contains(strings.ToLower(line), "enabled") {
			continue
		}
		s.MCPServers++
		lower := strings.ToLower(line)
		if strings.Contains(lower, "mcp-compressor") {
			s.MCPCompressed++
			level := compressionLevel(line)
			if level != "" && !strings.Contains(s.MCPCompression, level) {
				if s.MCPCompression != "" {
					s.MCPCompression += ", "
				}
				s.MCPCompression += level
			}
		}
	}
	if s.MCPServers == 0 {
		s.MCPToolSurface = "No enabled MCP servers detected"
		estimateMCPSavings(s)
		return
	}
	if s.MCPCompressed == 0 {
		s.MCPToolSurface = "Direct MCP surface"
		estimateMCPSavings(s)
		return
	}
	if s.MCPCompressed == s.MCPServers {
		s.MCPToolSurface = "Fully compressed MCP surface"
		estimateMCPSavings(s)
		return
	}
	s.MCPToolSurface = "Mixed compressed/direct MCP surface"
	estimateMCPSavings(s)
}

func estimateMCPSavings(s *Snapshot) {
	if s.MCPServers <= 0 {
		s.MCPSavingsMethod = "none"
		s.MCPSavingsFormula = "no enabled MCP servers detected"
		return
	}
	direct := s.MCPServers - s.MCPCompressed
	s.MCPBaselineTokens = s.MCPServers * estimatedDirectMCPServerTokens
	s.MCPCompressedTokens = direct*estimatedDirectMCPServerTokens + s.MCPCompressed*estimatedCompressedMCPServerTokens
	s.MCPTokensSaved = s.MCPBaselineTokens - s.MCPCompressedTokens
	if s.MCPBaselineTokens > 0 {
		s.MCPSavingsPct = float64(s.MCPTokensSaved) / float64(s.MCPBaselineTokens) * 100
	}
	s.MCPSavingsMethod = "estimated_tool_schema_tokens"
	s.MCPSavingsFormula = "baseline=enabled_servers*1800; compressed=direct*1800 + compressed*500; saved=baseline-compressed"
}

func compressionLevel(line string) string {
	fields := strings.Fields(line)
	for i, f := range fields {
		if f == "-c" || f == "--compression" {
			if i+1 < len(fields) {
				return fields[i+1]
			}
			return "default"
		}
		if strings.HasPrefix(f, "-c=") || strings.HasPrefix(f, "--compression=") {
			parts := strings.SplitN(f, "=", 2)
			if len(parts) == 2 && parts[1] != "" {
				return parts[1]
			}
		}
	}
	return ""
}

func StartDashboard(ctx context.Context, r Runner) (string, error) {
	if r == nil {
		r = ExecRunner{}
	}
	path, err := r.LookPath("hermes")
	if err != nil {
		return "", err
	}
	if er, ok := r.(interface {
		Start(context.Context, string, ...string) error
	}); ok {
		return "dashboard starting on http://127.0.0.1:9119", er.Start(ctx, path, "dashboard", "--skip-build", "--no-open")
	}
	return r.Run(ctx, path, "dashboard", "--skip-build", "--no-open")
}

func StopDashboard(ctx context.Context, r Runner) (string, error) {
	if r == nil {
		r = ExecRunner{}
	}
	path, err := r.LookPath("hermes")
	if err != nil {
		return "", err
	}
	return r.Run(ctx, path, "dashboard", "--stop")
}

func (ExecRunner) Start(ctx context.Context, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	if cmd.Process == nil {
		return errors.New("process did not start")
	}
	return cmd.Process.Release()
}
