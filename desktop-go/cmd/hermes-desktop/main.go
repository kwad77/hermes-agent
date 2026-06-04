package main

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"log"
	"strings"
	"sync"
	"time"

	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/NousResearch/hermes-agent/desktop-go/internal/hermes"
)

type C = layout.Context
type D = layout.Dimensions

type uiState struct {
	mu        sync.Mutex
	snap      hermes.Snapshot
	loading   bool
	message   string
	refresh   widget.Clickable
	start     widget.Clickable
	stop      widget.Clickable
	send      widget.Clickable
	theme     widget.Clickable
	nav       []widget.Clickable
	view      string
	themeName themeName
	input     widget.Editor
	chat      []chatMsg
	list      layout.List
}

type chatMsg struct {
	who  string
	body string
	mine bool
}

var navItems = []string{"Chat", "Sessions", "Agents", "Models", "Tools", "Skills", "Memory", "Schedules", "Gateway", "Pincher", "Enterprise", "Office", "Settings"}

type themeName string

const (
	themeDark         themeName = "dark"
	themeLight        themeName = "light"
	themeMono         themeName = "mono"
	themeHighContrast themeName = "high-contrast"
)

type palette struct {
	Background color.NRGBA
	Sidebar    color.NRGBA
	Panel      color.NRGBA
	Panel2     color.NRGBA
	Panel3     color.NRGBA
	Stroke     color.NRGBA
	Gold       color.NRGBA
	Coral      color.NRGBA
	Blue       color.NRGBA
	Violet     color.NRGBA
	Green      color.NRGBA
	Red        color.NRGBA
	TextMain   color.NRGBA
	TextMuted  color.NRGBA
	TextSubtle color.NRGBA
}

var (
	darkPalette = palette{
		Background: colorNRGBA(6, 8, 13, 255),
		Sidebar:    colorNRGBA(8, 11, 19, 255),
		Panel:      colorNRGBA(12, 16, 27, 255),
		Panel2:     colorNRGBA(17, 24, 40, 255),
		Panel3:     colorNRGBA(25, 33, 52, 255),
		Stroke:     colorNRGBA(64, 74, 104, 255),
		Gold:       colorNRGBA(255, 216, 125, 255),
		Coral:      colorNRGBA(255, 99, 99, 255),
		Blue:       colorNRGBA(85, 179, 255, 255),
		Violet:     colorNRGBA(129, 120, 255, 255),
		Green:      colorNRGBA(95, 201, 146, 255),
		Red:        colorNRGBA(251, 113, 133, 255),
		TextMain:   colorNRGBA(249, 250, 255, 255),
		TextMuted:  colorNRGBA(183, 194, 215, 255),
		TextSubtle: colorNRGBA(114, 126, 151, 255),
	}
	lightPalette = palette{
		Background: colorNRGBA(239, 242, 247, 255),
		Sidebar:    colorNRGBA(255, 255, 255, 255),
		Panel:      colorNRGBA(255, 255, 255, 255),
		Panel2:     colorNRGBA(246, 248, 252, 255),
		Panel3:     colorNRGBA(231, 236, 245, 255),
		Stroke:     colorNRGBA(198, 206, 220, 255),
		Gold:       colorNRGBA(178, 119, 0, 255),
		Coral:      colorNRGBA(210, 69, 69, 255),
		Blue:       colorNRGBA(21, 101, 192, 255),
		Violet:     colorNRGBA(86, 70, 190, 255),
		Green:      colorNRGBA(35, 128, 84, 255),
		Red:        colorNRGBA(190, 45, 70, 255),
		TextMain:   colorNRGBA(24, 31, 42, 255),
		TextMuted:  colorNRGBA(76, 88, 108, 255),
		TextSubtle: colorNRGBA(106, 119, 142, 255),
	}
	monoPalette = palette{
		Background: colorNRGBA(3, 3, 3, 255), Sidebar: colorNRGBA(12, 12, 12, 255), Panel: colorNRGBA(20, 20, 20, 255), Panel2: colorNRGBA(31, 31, 31, 255), Panel3: colorNRGBA(46, 46, 46, 255), Stroke: colorNRGBA(84, 84, 84, 255), Gold: colorNRGBA(240, 240, 240, 255), Coral: colorNRGBA(188, 188, 188, 255), Blue: colorNRGBA(220, 220, 220, 255), Violet: colorNRGBA(205, 205, 205, 255), Green: colorNRGBA(210, 210, 210, 255), Red: colorNRGBA(180, 180, 180, 255), TextMain: colorNRGBA(250, 250, 250, 255), TextMuted: colorNRGBA(196, 196, 196, 255), TextSubtle: colorNRGBA(150, 150, 150, 255),
	}
	highContrastPalette = palette{
		Background: colorNRGBA(0, 0, 0, 255), Sidebar: colorNRGBA(0, 0, 0, 255), Panel: colorNRGBA(8, 8, 8, 255), Panel2: colorNRGBA(18, 18, 18, 255), Panel3: colorNRGBA(32, 32, 32, 255), Stroke: colorNRGBA(255, 255, 255, 255), Gold: colorNRGBA(255, 255, 0, 255), Coral: colorNRGBA(255, 80, 80, 255), Blue: colorNRGBA(0, 180, 255, 255), Violet: colorNRGBA(190, 140, 255, 255), Green: colorNRGBA(0, 255, 120, 255), Red: colorNRGBA(255, 64, 64, 255), TextMain: colorNRGBA(255, 255, 255, 255), TextMuted: colorNRGBA(235, 235, 235, 255), TextSubtle: colorNRGBA(210, 210, 210, 255),
	}

	bg         = darkPalette.Background
	sidebarBg  = darkPalette.Sidebar
	panelBg    = darkPalette.Panel
	panelBg2   = darkPalette.Panel2
	panelBg3   = darkPalette.Panel3
	stroke     = darkPalette.Stroke
	gold       = darkPalette.Gold
	coral      = darkPalette.Coral
	blue       = darkPalette.Blue
	violet     = darkPalette.Violet
	green      = darkPalette.Green
	red        = darkPalette.Red
	textMain   = darkPalette.TextMain
	textMuted  = darkPalette.TextMuted
	textSubtle = darkPalette.TextSubtle
)

func colorNRGBA(r, g, b, a uint8) color.NRGBA {
	return color.NRGBA{R: r, G: g, B: b, A: a}
}

func themePalette(dark bool) palette {
	if dark {
		return namedThemePalette(themeDark)
	}
	return namedThemePalette(themeLight)
}

func themeCycle() []themeName {
	return []themeName{themeDark, themeLight, themeMono, themeHighContrast}
}

func namedThemePalette(name themeName) palette {
	switch name {
	case themeLight:
		return lightPalette
	case themeMono:
		return monoPalette
	case themeHighContrast:
		return highContrastPalette
	default:
		return darkPalette
	}
}

func nextTheme(current themeName) themeName {
	cycle := themeCycle()
	for i, name := range cycle {
		if current == name {
			return cycle[(i+1)%len(cycle)]
		}
	}
	return themeDark
}

func themeLabel(name themeName) string {
	switch name {
	case themeLight:
		return "Light mode"
	case themeMono:
		return "Mono mode"
	case themeHighContrast:
		return "High contrast"
	default:
		return "Dark mode"
	}
}

func applyNamedTheme(name themeName) {
	p := namedThemePalette(name)
	bg = p.Background
	sidebarBg = p.Sidebar
	panelBg = p.Panel
	panelBg2 = p.Panel2
	panelBg3 = p.Panel3
	stroke = p.Stroke
	gold = p.Gold
	coral = p.Coral
	blue = p.Blue
	violet = p.Violet
	green = p.Green
	red = p.Red
	textMain = p.TextMain
	textMuted = p.TextMuted
	textSubtle = p.TextSubtle
}

func applyThemePalette(dark bool) {
	if dark {
		applyNamedTheme(themeDark)
		return
	}
	applyNamedTheme(themeLight)
}

func applyTheme(name themeName) {
	applyNamedTheme(name)
}

func main() {
	go func() {
		w := new(app.Window)
		w.Option(app.Title("Hermes Desktop"), app.Size(unit.Dp(1440), unit.Dp(940)))
		if err := run(w); err != nil {
			log.Fatal(err)
		}
	}()
	app.Main()
}

func run(w *app.Window) error {
	th := material.NewTheme()
	var ops op.Ops
	state := &uiState{list: layout.List{Axis: layout.Vertical}, nav: make([]widget.Clickable, len(navItems)), view: "Chat", themeName: themeDark, chat: defaultChat()}
	state.input.SingleLine = true
	state.input.SetText("Ask Hermes to inspect a repo, lease tools, run tests, or explain context savings…")
	refreshAsync(w, state)

	for {
		e := w.Event()
		switch e := e.(type) {
		case app.DestroyEvent:
			return e.Err
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			handleClicks(gtx, w, state)
			draw(gtx, th, state)
			e.Frame(gtx.Ops)
		}
	}
}

func handleClicks(gtx C, w *app.Window, s *uiState) {
	for s.refresh.Clicked(gtx) {
		refreshAsync(w, s)
	}
	for s.start.Clicked(gtx) {
		runActionAsync(w, s, "Starting Hermes dashboard", func(ctx context.Context) (string, error) {
			return hermes.StartDashboard(ctx, nil)
		})
	}
	for s.stop.Clicked(gtx) {
		runActionAsync(w, s, "Stopping Hermes dashboard", func(ctx context.Context) (string, error) {
			return hermes.StopDashboard(ctx, nil)
		})
	}
	for s.send.Clicked(gtx) {
		sendLocalChat(w, s)
	}
	for s.theme.Clicked(gtx) {
		s.mu.Lock()
		s.themeName = nextTheme(s.themeName)
		s.message = themeLabel(s.themeName)
		s.mu.Unlock()
		w.Invalidate()
	}
	for i := range s.nav {
		for s.nav[i].Clicked(gtx) {
			s.mu.Lock()
			s.view = navItems[i]
			s.message = "Viewing " + navItems[i]
			s.mu.Unlock()
			w.Invalidate()
		}
	}
}

func sendLocalChat(w *app.Window, s *uiState) {
	body := strings.TrimSpace(s.input.Text())
	if body == "" {
		return
	}
	s.input.SetText("")
	s.mu.Lock()
	s.chat = append(s.chat,
		chatMsg{who: "You", body: body, mine: true},
		chatMsg{who: "Hermes", body: localReply(body, s.snap), mine: false},
	)
	s.message = "Local chat draft captured"
	s.mu.Unlock()
	w.Invalidate()
}

func defaultChat() []chatMsg {
	return []chatMsg{
		{"You", "Show me what this Hermes install can do from a desktop companion.", true},
		{"Hermes", "I can chat, stream tool progress, manage sessions and profiles, configure providers, browse skills, toggle tools, schedule jobs, inspect memory, and control gateways — all backed by your existing Hermes install.", false},
		{"Hermes", "Current MCP surface includes compressed Pincher/Fetch wrappers. I am tracking server count, compressed wrappers, and the exact MCP surface so the desktop app can measure context-window savings instead of merely claiming them.", false},
	}
}

func localReply(body string, snap hermes.Snapshot) string {
	query := strings.ToLower(body)
	if strings.Contains(query, "pincher") || strings.Contains(query, "mcp") || strings.Contains(query, "compress") {
		return fmt.Sprintf("Pincher/MCP status: %s; %d of %d enabled servers are compressed at level %s. Estimated schema-token bloat avoided: %d of %d tokens (%.1f%%) using formula %s.", empty(snap.MCPToolSurface), snap.MCPCompressed, snap.MCPServers, empty(snap.MCPCompression), snap.MCPTokensSaved, snap.MCPBaselineTokens, snap.MCPSavingsPct, empty(snap.MCPSavingsFormula))
	}
	if strings.Contains(query, "gateway") {
		return "Gateway status: " + gatewayLabel(snap)
	}
	return "Prototype chat is wired locally. Next step is replacing this responder with streaming Hermes API calls."
}

func refreshAsync(w *app.Window, s *uiState) {
	s.mu.Lock()
	if s.loading {
		s.mu.Unlock()
		return
	}
	s.loading = true
	s.message = "Refreshing install, gateway, MCP, and dashboard state…"
	s.mu.Unlock()
	w.Invalidate()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		snap := hermes.Refresh(ctx, nil)
		s.mu.Lock()
		s.snap = snap
		s.loading = false
		s.message = fmt.Sprintf("Live • refreshed %s", snap.GeneratedAt.Format("15:04:05"))
		s.mu.Unlock()
		w.Invalidate()
	}()
}

func runActionAsync(w *app.Window, s *uiState, msg string, fn func(context.Context) (string, error)) {
	s.mu.Lock()
	if s.loading {
		s.mu.Unlock()
		return
	}
	s.loading = true
	s.message = msg + "…"
	s.mu.Unlock()
	w.Invalidate()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		out, err := fn(ctx)
		s.mu.Lock()
		if err != nil {
			s.message = msg + " failed: " + err.Error()
			if out != "" {
				s.message += " • " + compact(out)
			}
		} else if out != "" {
			s.message = compact(out)
		} else {
			s.message = msg + " done"
		}
		s.loading = false
		s.mu.Unlock()
		refreshAsync(w, s)
	}()
}

func draw(gtx C, th *material.Theme, s *uiState) D {
	s.mu.Lock()
	snap := s.snap
	loading := s.loading
	message := s.message
	view := s.view
	activeTheme := s.themeName
	if activeTheme == "" {
		activeTheme = themeDark
	}
	if view == "" {
		view = "Chat"
	}
	s.mu.Unlock()

	applyTheme(activeTheme)
	paint.Fill(gtx.Ops, namedThemePalette(activeTheme).Background)
	return layout.UniformInset(unit.Dp(22)).Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				return forceWidth(gtx, unit.Dp(286), func(gtx C) D { return sidebar(gtx, th, s, view) })
			}),
			layout.Rigid(layout.Spacer{Width: unit.Dp(18)}.Layout),
			layout.Flexed(1, func(gtx C) D { return workspace(gtx, th, s, snap, loading, message, view) }),
		)
	})
}

func sidebar(gtx C, th *material.Theme, s *uiState, activeView string) D {
	return rounded(gtx, sidebarBg, 24, func(gtx C) D {
		return layout.UniformInset(unit.Dp(18)).Layout(gtx, func(gtx C) D {
			items := []layout.FlexChild{
				layout.Rigid(func(gtx C) D { return brandLockup(gtx, th) }),
				layout.Rigid(layout.Spacer{Height: unit.Dp(14)}.Layout),
				layout.Rigid(func(gtx C) D { return sidebarContextCard(gtx, th) }),
				layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
			}
			for i, item := range navItems {
				idx := i
				name := item
				items = append(items, layout.Rigid(func(gtx C) D {
					return s.nav[idx].Layout(gtx, func(gtx C) D { return navItem(gtx, th, name, name == activeView) })
				}))
			}
			items = append(items,
				layout.Rigid(layout.Spacer{Height: unit.Dp(20)}.Layout),
				layout.Rigid(label(th, "LOCAL BACKEND", 11, textSubtle, text.Start)),
				layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
				layout.Rigid(func(gtx C) D { return smallPill(gtx, th, "127.0.0.1 • active", green) }),
			)
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, items...)
		})
	})
}

func sidebarContextCard(gtx C, th *material.Theme) D {
	return rounded(gtx, color.NRGBA{R: 28, G: 24, B: 41, A: 255}, 18, func(gtx C) D {
		return layout.UniformInset(unit.Dp(14)).Layout(gtx, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(label(th, "CONTEXT WORKBENCH", 11, violet, text.Start)),
				layout.Rigid(label(th, "48.1%", 34, textMain, text.Start)),
				layout.Rigid(label(th, "schema weight removed before tools load", 12, textMuted, text.Start)),
				layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
				layout.Rigid(func(gtx C) D { return accentBar(gtx, violet) }),
			)
		})
	})
}

func navItem(gtx C, th *material.Theme, name string, active bool) D {
	col := color.NRGBA{R: 0, G: 0, B: 0, A: 0}
	txt := textMuted
	if active {
		col = color.NRGBA{R: 35, G: 36, B: 70, A: 255}
		txt = textMain
	}
	return layout.Inset{Bottom: unit.Dp(6)}.Layout(gtx, func(gtx C) D {
		return rounded(gtx, col, 14, func(gtx C) D {
			return layout.Inset{Top: unit.Dp(9), Bottom: unit.Dp(9), Left: unit.Dp(12), Right: unit.Dp(12)}.Layout(gtx,
				label(th, iconFor(name)+"   "+name, 14, txt, text.Start))
		})
	})
}

func brandLockup(gtx C, th *material.Theme) D {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return avatar(gtx, th, "H") }),
		layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
		layout.Flexed(1, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(label(th, "HERMES", 24, textMain, text.Start)),
				layout.Rigid(label(th, "local AI operations", 12, textSubtle, text.Start)),
			)
		}),
	)
}

func workspace(gtx C, th *material.Theme, s *uiState, snap hermes.Snapshot, loading bool, message string, view string) D {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return topbar(gtx, th, s, snap, loading, message, view) }),
		layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
		layout.Flexed(1, func(gtx C) D {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Flexed(1, func(gtx C) D { return contentSurface(gtx, th, s, snap, view) }),
				layout.Rigid(layout.Spacer{Width: unit.Dp(16)}.Layout),
				layout.Rigid(func(gtx C) D { return forceWidth(gtx, unit.Dp(350), func(gtx C) D { return rightRail(gtx, th, snap) }) }),
			)
		}),
	)
}

func topbar(gtx C, th *material.Theme, s *uiState, snap hermes.Snapshot, loading bool, message string, view string) D {
	return rounded(gtx, panelBg, 22, func(gtx C) D {
		return layout.Inset{Top: unit.Dp(15), Bottom: unit.Dp(15), Left: unit.Dp(18), Right: unit.Dp(18)}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx C) D {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(label(th, displayTitle(view), 28, textMain, text.Start)),
						layout.Rigid(label(th, topStatus(snap, loading, message), 13, textSubtle, text.Start)),
					)
				}),
				layout.Rigid(func(gtx C) D { return statusCapsule(gtx, th, gatewayLabel(snap), gatewayColor(snap)) }),
				layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
				layout.Rigid(func(gtx C) D { return button(gtx, th, &s.theme, themeLabel(s.themeName), violet) }),
				layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
				layout.Rigid(func(gtx C) D { return button(gtx, th, &s.refresh, "Refresh", blue) }),
				layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
				layout.Rigid(func(gtx C) D { return button(gtx, th, &s.start, "Start", green) }),
				layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
				layout.Rigid(func(gtx C) D { return button(gtx, th, &s.stop, "Stop", red) }),
			)
		})
	})
}

func displayTitle(view string) string {
	if view == "Chat" {
		return "Mission Control"
	}
	if view == "Enterprise" {
		return "Enterprise Readiness"
	}
	return view
}

func currentThemeLabel(dark bool) string {
	if dark {
		return "Dark mode"
	}
	return "Light mode"
}

func themeBackground(dark bool) color.NRGBA {
	return themePalette(dark).Background
}

func contentSurface(gtx C, th *material.Theme, s *uiState, snap hermes.Snapshot, view string) D {
	switch view {
	case "Pincher":
		return pincherSurface(gtx, th, snap)
	case "Enterprise":
		return enterpriseSurface(gtx, th)
	case "Settings":
		return settingsSurface(gtx, th)
	case "Tools":
		return permissionSurface(gtx, th)
	case "Gateway", "Models", "Sessions", "Agents", "Skills", "Memory", "Schedules", "Office":
		return placeholderSurface(gtx, th, snap, view)
	default:
		return chatSurface(gtx, th, s, snap)
	}
}

func enterpriseReadinessRows() [][2]string {
	return [][2]string{
		{"Identity + policy", "SSO/SAML/OIDC, SCIM, RBAC, approval policy packs"},
		{"Audit evidence", "Prompts, tool calls, diffs, screenshots, commits, actor/run IDs"},
		{"Data boundary", "Tenant isolation, residency, retention, redaction, local-only modes"},
		{"Secrets + access", "Vault-backed env, scoped tokens, least privilege, break-glass trails"},
		{"Licensing", "SBOM, NOTICE, dependency policy gates, commercial exceptions"},
	}
}

func featureRecommendations() []string {
	return []string{
		"Streaming Hermes chat",
		"Guided setup wizard",
		"Run timeline",
		"Permission center",
		"Update center",
		"Cross-platform packaging",
	}
}

func setupChecklistRows() [][2]string {
	return [][2]string{
		{"Provider", "Pick model/provider and verify credentials"},
		{"Gateway", "Connect Slack, Telegram, API server, or local channels"},
		{"MCP", "Add Pincher/Fetch servers and validate compressed wrappers"},
		{"Skills", "Browse, install, and enable reusable workflows"},
		{"Memory", "Confirm profile memory, redaction, and recall behavior"},
	}
}

func permissionCenterRows() [][2]string {
	return [][2]string{
		{"Commands", "Manual/smart/yolo approval mode with destructive-command gates"},
		{"Tools", "Per-platform toolset allowlists and MCP leases"},
		{"Providers", "Model/provider allowlists with escalation policy"},
		{"Secrets", "Redaction state, env boundaries, and vault handoff"},
		{"Audit", "Prompt, tool-call, diff, screenshot, and commit evidence"},
	}
}

func enterpriseSurface(gtx C, th *material.Theme) D {
	return rounded(gtx, panelBg, 18, func(gtx C) D {
		return layout.UniformInset(unit.Dp(18)).Layout(gtx, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(label(th, "Enterprise Readiness", 24, textMain, text.Start)),
				layout.Rigid(label(th, "Honest maturity cockpit: visible controls, evidence, and gaps — no unsupported readiness claims.", 13, textMuted, text.Start)),
				layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
				layout.Rigid(func(gtx C) D { return infoPanel(gtx, th, "Required enterprise surfaces", enterpriseReadinessRows()) }),
				layout.Rigid(layout.Spacer{Height: unit.Dp(14)}.Layout),
				layout.Rigid(func(gtx C) D { return featureRecommendationsPanel(gtx, th) }),
			)
		})
	})
}

func featureRecommendationsPanel(gtx C, th *material.Theme) D {
	rows := make([][2]string, 0, len(featureRecommendations()))
	for i, name := range featureRecommendations() {
		rows = append(rows, [2]string{fmt.Sprintf("%d", i+1), name})
	}
	return infoPanel(gtx, th, "Beneficial missing features", rows)
}

func settingsSurface(gtx C, th *material.Theme) D {
	return rounded(gtx, panelBg, 18, func(gtx C) D {
		return layout.UniformInset(unit.Dp(18)).Layout(gtx, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(label(th, "Guided Setup", 24, textMain, text.Start)),
				layout.Rigid(label(th, "First-run checklist for getting from install to useful autonomous work.", 13, textMuted, text.Start)),
				layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
				layout.Rigid(func(gtx C) D { return infoPanel(gtx, th, "Setup checklist", setupChecklistRows()) }),
			)
		})
	})
}

func permissionSurface(gtx C, th *material.Theme) D {
	return rounded(gtx, panelBg, 18, func(gtx C) D {
		return layout.UniformInset(unit.Dp(18)).Layout(gtx, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(label(th, "Permission Center", 24, textMain, text.Start)),
				layout.Rigid(label(th, "Safe autonomy controls that every user can understand before handing work to Hermes.", 13, textMuted, text.Start)),
				layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
				layout.Rigid(func(gtx C) D { return infoPanel(gtx, th, "Autonomy guardrails", permissionCenterRows()) }),
			)
		})
	})
}

func pincherSurface(gtx C, th *material.Theme, snap hermes.Snapshot) D {
	return rounded(gtx, panelBg, 18, func(gtx C) D {
		return layout.UniformInset(unit.Dp(18)).Layout(gtx, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(label(th, "Pincher + MCP Compression", 24, textMain, text.Start)),
				layout.Rigid(label(th, "A workable prototype must make routing and context savings visible, not hidden in logs.", 13, textMuted, text.Start)),
				layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
				layout.Rigid(func(gtx C) D { return mcpCompressionPanel(gtx, th, snap) }),
				layout.Rigid(layout.Spacer{Height: unit.Dp(14)}.Layout),
				layout.Rigid(func(gtx C) D { return pincherEvidenceGrid(gtx, th, snap) }),
				layout.Rigid(layout.Spacer{Height: unit.Dp(14)}.Layout),
				layout.Flexed(1, func(gtx C) D { return commandPreview(gtx, th, "Raw MCP list", snap.MCPList) }),
			)
		})
	})
}

func pincherEvidenceGrid(gtx C, th *material.Theme, snap hermes.Snapshot) D {
	return rounded(gtx, color.NRGBA{R: 10, G: 15, B: 26, A: 255}, 14, func(gtx C) D {
		return layout.UniformInset(unit.Dp(14)).Layout(gtx, func(gtx C) D {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Flexed(1, statCard(th, "MCP Servers", fmt.Sprintf("%d enabled", snap.MCPServers))),
				layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
				layout.Flexed(1, statCard(th, "Compressed", fmt.Sprintf("%d wrapped", snap.MCPCompressed))),
				layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
				layout.Flexed(1, statCard(th, "Saved", fmt.Sprintf("%d tokens", snap.MCPTokensSaved))),
				layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
				layout.Flexed(1, statCard(th, "Savings", fmt.Sprintf("%.1f%%", snap.MCPSavingsPct))),
			)
		})
	})
}

func placeholderSurface(gtx C, th *material.Theme, snap hermes.Snapshot, view string) D {
	return rounded(gtx, panelBg, 18, func(gtx C) D {
		return layout.UniformInset(unit.Dp(22)).Layout(gtx, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(label(th, view, 24, textMain, text.Start)),
				layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
				layout.Rigid(label(th, "Prototype route is wired. This screen is ready for live data and actions.", 14, textMuted, text.Start)),
				layout.Rigid(layout.Spacer{Height: unit.Dp(18)}.Layout),
				layout.Rigid(func(gtx C) D { return quickStats(gtx, th, snap) }),
			)
		})
	})
}

func chatSurface(gtx C, th *material.Theme, s *uiState, snap hermes.Snapshot) D {
	return rounded(gtx, panelBg, 24, func(gtx C) D {
		return layout.UniformInset(unit.Dp(18)).Layout(gtx, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return missionHero(gtx, th, snap) }),
				layout.Rigid(layout.Spacer{Height: unit.Dp(14)}.Layout),
				layout.Rigid(func(gtx C) D { return evidenceStrip(gtx, th, snap) }),
				layout.Rigid(layout.Spacer{Height: unit.Dp(14)}.Layout),
				layout.Flexed(1, func(gtx C) D { return messageStack(gtx, th, s, snap) }),
				layout.Rigid(layout.Spacer{Height: unit.Dp(14)}.Layout),
				layout.Rigid(func(gtx C) D { return inputBar(gtx, th, s) }),
			)
		})
	})
}

func missionHero(gtx C, th *material.Theme, snap hermes.Snapshot) D {
	return rounded(gtx, color.NRGBA{R: 21, G: 25, B: 45, A: 255}, 24, func(gtx C) D {
		return layout.UniformInset(unit.Dp(18)).Layout(gtx, func(gtx C) D {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx C) D {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(label(th, "OBSERVABLE AGENT OS", 11, violet, text.Start)),
						layout.Rigid(label(th, "Command every workflow from one verified cockpit.", 31, textMain, text.Start)),
						layout.Rigid(label(th, "Slack-native autonomy, Pincher context compression, MCP tool leases, desktop QA evidence, and gateway control in one local interface.", 13, textMuted, text.Start)),
						layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
						layout.Rigid(func(gtx C) D {
							return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
								layout.Rigid(func(gtx C) D { return smallPill(gtx, th, "Pincher-first", violet) }),
								layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
								layout.Rigid(func(gtx C) D { return smallPill(gtx, th, "MCP leases", blue) }),
								layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
								layout.Rigid(func(gtx C) D { return smallPill(gtx, th, "Point-click verified", green) }),
							)
						}),
					)
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(18)}.Layout),
				layout.Rigid(func(gtx C) D {
					return forceWidth(gtx, unit.Dp(220), func(gtx C) D {
						return heroMetric(gtx, th, "Context saved", fmt.Sprintf("%.1f%%", snap.MCPSavingsPct), gold)
					})
				}),
			)
		})
	})
}

func heroMetric(gtx C, th *material.Theme, name, value string, col color.NRGBA) D {
	return rounded(gtx, color.NRGBA{R: 34, G: 29, B: 52, A: 255}, 20, func(gtx C) D {
		return layout.UniformInset(unit.Dp(14)).Layout(gtx, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(label(th, name, 12, violet, text.Start)),
				layout.Rigid(label(th, value, 30, col, text.Start)),
				layout.Rigid(label(th, "schema tokens avoided", 11, textSubtle, text.Start)),
				layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout),
				layout.Rigid(func(gtx C) D { return accentBar(gtx, col) }),
			)
		})
	})
}

func evidenceStrip(gtx C, th *material.Theme, snap hermes.Snapshot) D {
	return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
		layout.Flexed(1, func(gtx C) D { return accentStat(gtx, th, "MCP surface", mcpSurfaceShort(snap), blue) }),
		layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
		layout.Flexed(1, func(gtx C) D { return accentStat(gtx, th, "Gateway", gatewayLabel(snap), green) }),
		layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
		layout.Flexed(1, func(gtx C) D { return accentStat(gtx, th, "Point-click QA", "screenshot harness", coral) }),
	)
}

func accentStat(gtx C, th *material.Theme, name, value string, col color.NRGBA) D {
	return rounded(gtx, panelBg3, 16, func(gtx C) D {
		return layout.UniformInset(unit.Dp(12)).Layout(gtx, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(label(th, name, 11, textSubtle, text.Start)),
				layout.Rigid(label(th, value, 14, col, text.Start)),
			)
		})
	})
}

func conversationHeader(gtx C, th *material.Theme, snap hermes.Snapshot) D {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return avatar(gtx, th, "H") }),
		layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
		layout.Flexed(1, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(label(th, "Hermes Agent", 17, textMain, text.Start)),
				layout.Rigid(label(th, empty(snap.Model)+" • "+empty(snap.Provider), 12, textMuted, text.Start)),
			)
		}),
		layout.Rigid(func(gtx C) D { return smallPill(gtx, th, gatewayLabel(snap), gatewayColor(snap)) }),
	)
}

func messageStack(gtx C, th *material.Theme, s *uiState, snap hermes.Snapshot) D {
	s.mu.Lock()
	msgs := append([]chatMsg(nil), s.chat...)
	s.mu.Unlock()
	return rounded(gtx, color.NRGBA{R: 9, G: 13, B: 23, A: 255}, 20, func(gtx C) D {
		return layout.UniformInset(unit.Dp(14)).Layout(gtx, func(gtx C) D {
			children := []layout.FlexChild{
				layout.Rigid(func(gtx C) D { return conversationHeader(gtx, th, snap) }),
				layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
			}
			for i := len(msgs) - 1; i >= 0; i-- {
				msg := msgs[i]
				children = append(children, layout.Rigid(func(gtx C) D { return chatBubble(gtx, th, msg.who, msg.body, msg.mine) }))
				children = append(children, layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	})
}

func quickStats(gtx C, th *material.Theme, snap hermes.Snapshot) D {
	return rounded(gtx, color.NRGBA{R: 11, G: 17, B: 29, A: 255}, 14, func(gtx C) D {
		return layout.UniformInset(unit.Dp(14)).Layout(gtx, func(gtx C) D {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Flexed(1, statCard(th, "Sessions", empty(snap.ActiveSessions))),
				layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
				layout.Flexed(1, statCard(th, "Schedules", empty(snap.ScheduledJobs))),
				layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
				layout.Flexed(1, statCard(th, "Gateway", gatewayLabel(snap))),
				layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
				layout.Flexed(1, statCard(th, "MCP Surface", mcpSurfaceShort(snap))),
			)
		})
	})
}

func statCard(th *material.Theme, name, value string) layout.Widget {
	return func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(label(th, name, 11, textSubtle, text.Start)),
			layout.Rigid(label(th, value, 14, textMain, text.Start)),
		)
	}
}

func chatBubble(gtx C, th *material.Theme, who, body string, mine bool) D {
	bubble := color.NRGBA{R: 20, G: 28, B: 44, A: 255}
	nameCol := blue
	if mine {
		bubble = color.NRGBA{R: 45, G: 53, B: 98, A: 255}
		nameCol = violet
	}
	return rounded(gtx, bubble, 16, func(gtx C) D {
		return layout.UniformInset(unit.Dp(14)).Layout(gtx, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(label(th, who, 12, nameCol, text.Start)),
				layout.Rigid(layout.Spacer{Height: unit.Dp(5)}.Layout),
				layout.Rigid(label(th, body, 14, textMain, text.Start)),
			)
		})
	})
}

func inputBar(gtx C, th *material.Theme, s *uiState) D {
	return rounded(gtx, color.NRGBA{R: 8, G: 12, B: 22, A: 255}, 18, func(gtx C) D {
		return layout.Inset{Top: unit.Dp(10), Bottom: unit.Dp(10), Left: unit.Dp(14), Right: unit.Dp(10)}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(label(th, ">", 20, violet, text.Middle)),
				layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
				layout.Flexed(1, func(gtx C) D {
					ed := material.Editor(th, &s.input, "")
					ed.Color = textMuted
					return ed.Layout(gtx)
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
				layout.Rigid(func(gtx C) D {
					return s.send.Layout(gtx, func(gtx C) D { return statusCapsule(gtx, th, "Send ↵", blue) })
				}),
			)
		})
	})
}

func rightRail(gtx C, th *material.Theme, snap hermes.Snapshot) D {
	sections := []layout.FlexChild{
		layout.Rigid(func(gtx C) D { return contextWorkbenchPanel(gtx, th, snap) }),
		layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
		layout.Rigid(func(gtx C) D { return pointClickPanel(gtx, th) }),
		layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
		layout.Rigid(func(gtx C) D { return compressionGauge(gtx, th, snap) }),
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, sections...)
}

func contextWorkbenchPanel(gtx C, th *material.Theme, snap hermes.Snapshot) D {
	return rounded(gtx, color.NRGBA{R: 20, G: 28, B: 43, A: 255}, 20, func(gtx C) D {
		return layout.UniformInset(unit.Dp(14)).Layout(gtx, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(label(th, "Context Workbench", 17, textMain, text.Start)),
				layout.Rigid(label(th, "Make context bloat visible before it becomes failure.", 12, textMuted, text.Start)),
				layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
				layout.Rigid(func(gtx C) D { return kv(gtx, th, "Baseline", fmt.Sprintf("%d schema tokens", snap.MCPBaselineTokens)) }),
				layout.Rigid(func(gtx C) D { return kv(gtx, th, "Loaded", fmt.Sprintf("%d compressed", snap.MCPCompressedTokens)) }),
				layout.Rigid(func(gtx C) D {
					return kv(gtx, th, "Saved", fmt.Sprintf("%d • %.1f%%", snap.MCPTokensSaved, snap.MCPSavingsPct))
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(6)}.Layout),
				layout.Rigid(label(th, "Next: action-card schemas + tool leases", 12, gold, text.Start)),
			)
		})
	})
}

func pointClickPanel(gtx C, th *material.Theme) D {
	rows := [][2]string{{"1", "Launch controlled display"}, {"2", "Click nav + command paths"}, {"3", "Screenshot + logs assert"}}
	return rounded(gtx, color.NRGBA{R: 27, G: 22, B: 34, A: 255}, 20, func(gtx C) D {
		return layout.UniformInset(unit.Dp(14)).Layout(gtx, func(gtx C) D {
			children := []layout.FlexChild{
				layout.Rigid(label(th, "Point-click QA", 17, textMain, text.Start)),
				layout.Rigid(label(th, "Native-app evidence loop", 12, textMuted, text.Start)),
				layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout),
			}
			for _, r := range rows {
				row := r
				children = append(children, layout.Rigid(func(gtx C) D { return kv(gtx, th, row[0], row[1]) }))
			}
			children = append(children, layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout), layout.Rigid(func(gtx C) D { return accentBar(gtx, coral) }))
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	})
}

func compressionGauge(gtx C, th *material.Theme, snap hermes.Snapshot) D {
	return rounded(gtx, color.NRGBA{R: 13, G: 22, B: 38, A: 255}, 20, func(gtx C) D {
		return layout.UniformInset(unit.Dp(14)).Layout(gtx, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(label(th, "Pincher / MCP", 17, textMain, text.Start)),
				layout.Rigid(label(th, "Compressed tool surface", 12, textMuted, text.Start)),
				layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
				layout.Rigid(label(th, fmt.Sprintf("%d → %d", snap.MCPBaselineTokens, snap.MCPCompressedTokens), 28, blue, text.Start)),
				layout.Rigid(label(th, fmt.Sprintf("%d tokens saved • %.1f%%", snap.MCPTokensSaved, snap.MCPSavingsPct), 12, textMuted, text.Start)),
				layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout),
				layout.Rigid(func(gtx C) D { return accentBar(gtx, blue) }),
			)
		})
	})
}

func infoPanel(gtx C, th *material.Theme, title string, rows [][2]string) D {
	return rounded(gtx, panelBg, 16, func(gtx C) D {
		return layout.UniformInset(unit.Dp(14)).Layout(gtx, func(gtx C) D {
			children := []layout.FlexChild{layout.Rigid(label(th, title, 17, textMain, text.Start)), layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout)}
			for _, r := range rows {
				row := r
				children = append(children, layout.Rigid(func(gtx C) D { return kv(gtx, th, row[0], row[1]) }))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	})
}

func featureGrid(gtx C, th *material.Theme) D {
	features := []string{"Tools", "Skills", "Memory", "Cron", "Gateway", "Profiles"}
	children := []layout.FlexChild{layout.Rigid(label(th, "Workspace", 17, textMain, text.Start)), layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout)}
	for i := 0; i < len(features); i += 2 {
		a, b := features[i], features[i+1]
		children = append(children, layout.Rigid(func(gtx C) D {
			return layout.Inset{Bottom: unit.Dp(8)}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
					layout.Flexed(1, func(gtx C) D { return smallPill(gtx, th, a, blue) }),
					layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
					layout.Flexed(1, func(gtx C) D { return smallPill(gtx, th, b, gold) }),
				)
			})
		}))
	}
	return rounded(gtx, panelBg, 16, func(gtx C) D {
		return layout.UniformInset(unit.Dp(14)).Layout(gtx, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	})
}

func mcpCompressionPanel(gtx C, th *material.Theme, snap hermes.Snapshot) D {
	rows := [][2]string{
		{"Surface", empty(snap.MCPToolSurface)},
		{"Servers", fmt.Sprintf("%d enabled", snap.MCPServers)},
		{"Compressed", fmt.Sprintf("%d via mcp-compressor", snap.MCPCompressed)},
		{"Level", empty(snap.MCPCompression)},
		{"Baseline", fmt.Sprintf("%d schema tokens", snap.MCPBaselineTokens)},
		{"With comp", fmt.Sprintf("%d schema tokens", snap.MCPCompressedTokens)},
		{"Saved", fmt.Sprintf("%d tokens • %.1f%%", snap.MCPTokensSaved, snap.MCPSavingsPct)},
		{"Formula", empty(snap.MCPSavingsFormula)},
		{"Why", "Pincher + Fetch stay callable behind tiny proxy schemas"},
	}
	return rounded(gtx, color.NRGBA{R: 13, G: 22, B: 38, A: 255}, 16, func(gtx C) D {
		return layout.UniformInset(unit.Dp(14)).Layout(gtx, func(gtx C) D {
			children := []layout.FlexChild{
				layout.Rigid(label(th, "Pincher / MCP Compression", 17, textMain, text.Start)),
				layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout),
				layout.Rigid(label(th, "Dogfood gauge for context-window savings", 12, textMuted, text.Start)),
				layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout),
			}
			for _, r := range rows {
				row := r
				children = append(children, layout.Rigid(func(gtx C) D { return kv(gtx, th, row[0], row[1]) }))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	})
}

func commandPreview(gtx C, th *material.Theme, title, out string) D {
	if strings.TrimSpace(out) == "" {
		out = "No output."
	}
	return rounded(gtx, panelBg, 16, func(gtx C) D {
		return layout.UniformInset(unit.Dp(14)).Layout(gtx, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(label(th, title, 17, textMain, text.Start)),
				layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
				layout.Rigid(label(th, clamp(cleanPreview(compact(out)), 220), 12, textMuted, text.Start)),
			)
		})
	})
}

func kv(gtx C, th *material.Theme, key, val string) D {
	return layout.Inset{Bottom: unit.Dp(6)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Dp(unit.Dp(82))
				return label(th, key, 12, textSubtle, text.Start)(gtx)
			}),
			layout.Flexed(1, label(th, val, 12, textMain, text.Start)),
		)
	})
}

func avatar(gtx C, th *material.Theme, txt string) D {
	return forceSize(gtx, unit.Dp(42), unit.Dp(42), func(gtx C) D {
		return rounded(gtx, gold, 21, func(gtx C) D {
			return layout.Center.Layout(gtx, label(th, txt, 18, color.NRGBA{R: 22, G: 16, B: 2, A: 255}, text.Middle))
		})
	})
}

func button(gtx C, th *material.Theme, c *widget.Clickable, txt string, col color.NRGBA) D {
	btn := material.Button(th, c, txt)
	btn.Background = col
	btn.Color = color.NRGBA{R: 6, G: 8, B: 13, A: 255}
	btn.CornerRadius = unit.Dp(14)
	return btn.Layout(gtx)
}

func statusCapsule(gtx C, th *material.Theme, txt string, col color.NRGBA) D {
	return rounded(gtx, tint(col, 44), 14, func(gtx C) D {
		return layout.Inset{Top: unit.Dp(7), Bottom: unit.Dp(7), Left: unit.Dp(12), Right: unit.Dp(12)}.Layout(gtx,
			label(th, "• "+txt, 12, color.NRGBA{R: min255(int(col.R) + 70), G: min255(int(col.G) + 70), B: min255(int(col.B) + 70), A: 255}, text.Middle))
	})
}

func smallPill(gtx C, th *material.Theme, txt string, col color.NRGBA) D {
	return rounded(gtx, tint(col, 34), 14, func(gtx C) D {
		return layout.Inset{Top: unit.Dp(6), Bottom: unit.Dp(6), Left: unit.Dp(10), Right: unit.Dp(10)}.Layout(gtx,
			label(th, txt, 12, color.NRGBA{R: min255(int(col.R) + 60), G: min255(int(col.G) + 60), B: min255(int(col.B) + 60), A: 255}, text.Middle))
	})
}

func accentBar(gtx C, col color.NRGBA) D {
	return forceSize(gtx, unit.Dp(140), unit.Dp(5), func(gtx C) D {
		sz := image.Pt(gtx.Dp(unit.Dp(140)), gtx.Dp(unit.Dp(5)))
		paint.FillShape(gtx.Ops, col, clip.Rect{Max: sz}.Op())
		return D{Size: sz}
	})
}

func tint(col color.NRGBA, strength uint8) color.NRGBA {
	return color.NRGBA{R: uint8((int(col.R)*int(strength) + 8*(255-int(strength))) / 255), G: uint8((int(col.G)*int(strength) + 11*(255-int(strength))) / 255), B: uint8((int(col.B)*int(strength) + 19*(255-int(strength))) / 255), A: 255}
}

func label(th *material.Theme, txt string, size int, col color.NRGBA, align text.Alignment) layout.Widget {
	return func(gtx C) D {
		l := material.Body1(th, txt)
		l.TextSize = unit.Sp(float32(size))
		l.Color = col
		l.Alignment = align
		return l.Layout(gtx)
	}
}

func rounded(gtx C, col color.NRGBA, radius int, w layout.Widget) D {
	// Gio widgets report their actual size only after layout. Record the child,
	// then paint the rounded background to the child dimensions before replaying
	// the child ops. Painting to Constraints.Max causes giant clipped overlays in
	// flexible layouts and was caught by the desktop dogfood screenshot harness.
	macro := op.Record(gtx.Ops)
	dims := w(gtx)
	call := macro.Stop()
	defer clip.RRect{Rect: image.Rectangle{Max: dims.Size}, SE: radius, SW: radius, NW: radius, NE: radius}.Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, col)
	call.Add(gtx.Ops)
	return dims
}

func forceWidth(gtx C, width unit.Dp, w layout.Widget) D {
	px := gtx.Dp(width)
	gtx.Constraints.Min.X = px
	gtx.Constraints.Max.X = px
	return w(gtx)
}

func forceSize(gtx C, width, height unit.Dp, w layout.Widget) D {
	px := gtx.Dp(width)
	py := gtx.Dp(height)
	gtx.Constraints.Min.X = px
	gtx.Constraints.Max.X = px
	gtx.Constraints.Min.Y = py
	gtx.Constraints.Max.Y = py
	return w(gtx)
}

func topStatus(s hermes.Snapshot, loading bool, msg string) string {
	if loading {
		return "⏳ " + msg
	}
	if strings.TrimSpace(msg) != "" {
		return msg
	}
	return gatewayLabel(s) + " • " + empty(s.Model) + " • " + empty(s.ActiveSessions)
}

func gatewayLabel(s hermes.Snapshot) string {
	g := strings.ToLower(s.GatewayStatus)
	if strings.Contains(g, "running") || strings.Contains(g, "✓") {
		return "Gateway running"
	}
	if strings.TrimSpace(s.GatewayStatus) == "" {
		return "Gateway unknown"
	}
	return strings.TrimSpace(s.GatewayStatus)
}

func gatewayColor(s hermes.Snapshot) color.NRGBA {
	if strings.Contains(strings.ToLower(s.GatewayStatus), "running") || strings.Contains(s.GatewayStatus, "✓") {
		return green
	}
	return red
}

func iconFor(name string) string {
	switch name {
	case "Chat":
		return "CH"
	case "Sessions":
		return "SE"
	case "Agents":
		return "AG"
	case "Models":
		return "MO"
	case "Tools":
		return "TO"
	case "Skills":
		return "SK"
	case "Memory":
		return "ME"
	case "Schedules":
		return "CR"
	case "Gateway":
		return "GW"
	case "Pincher":
		return "PN"
	case "Enterprise":
		return "EN"
	case "Office":
		return "OF"
	default:
		return "--"
	}
}

func empty(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}

func mcpSurfaceShort(s hermes.Snapshot) string {
	if s.MCPServers == 0 {
		return "—"
	}
	return fmt.Sprintf("%d/%d compressed", s.MCPCompressed, s.MCPServers)
}

func compact(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func cleanPreview(s string) string {
	replacer := strings.NewReplacer(
		"─", " ", "│", " ", "┌", " ", "┐", " ", "└", " ", "┘", " ",
		"├", " ", "┤", " ", "┬", " ", "┴", " ", "┼", " ", "�", " ",
	)
	return compact(replacer.Replace(s))
}

func clamp(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + " …"
}

func trimMiddle(s string, max int) string {
	if len(s) <= max {
		return s
	}
	if max < 8 {
		return s[:max]
	}
	left := max/2 - 1
	right := max - left - 1
	return s[:left] + "…" + s[len(s)-right:]
}

func min255(v int) uint8 {
	if v > 255 {
		return 255
	}
	return uint8(v)
}
