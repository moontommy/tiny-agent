package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"time"

	bubbletea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/pelletier/go-toml/v2"
)

type fileConfig struct {
	IP      string `toml:"ip"`
	Port    int    `toml:"port"`
	Refresh int    `toml:"refresh"`
}

type config struct {
	ip      string
	port    int
	refresh time.Duration
}

type infoResponse struct {
	OS           string `json:"os"`
	Architecture string `json:"architecture"`
	GoVersion    string `json:"go_version"`
	CPU          struct {
		Cores    int     `json:"cores"`
		UsagePct float64 `json:"usage_pct"`
	} `json:"cpu"`
	Memory struct {
		TotalMB     float64 `json:"total_mb"`
		UsedMB      float64 `json:"used_mb"`
		FreeMB      float64 `json:"free_mb"`
		AvailableMB float64 `json:"available_mb"`
		UsagePct    float64 `json:"usage_pct"`
	} `json:"memory"`
	Storage struct {
		Path     string  `json:"path"`
		TotalGB  float64 `json:"total_gb"`
		UsedGB   float64 `json:"used_gb"`
		FreeGB   float64 `json:"free_gb"`
		UsagePct float64 `json:"usage_pct"`
	} `json:"storage"`
}

type fetchedMsg struct {
	info infoResponse
	err  error
	at   time.Time
}

type tickMsg time.Time

type model struct {
	config  config
	client  *http.Client
	info    *infoResponse
	err     error
	lastAt  time.Time
	loading bool
	width   int
	height  int
}

func main() {
	cfg, err := loadConfig(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}

	m := model{
		config:  cfg,
		client:  &http.Client{Timeout: 3 * time.Second},
		loading: true,
	}

	p := bubbletea.NewProgram(m, bubbletea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "monitor error: %v\n", err)
		os.Exit(1)
	}
}

func loadConfig(args []string) (config, error) {
	flags := flag.NewFlagSet("tiny-agent-monitor", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	configPath := flags.String("config", "", "TOML config file (default: ./monitor.toml when present)")
	ip := flags.String("ip", "", "tiny agent IP address")
	port := flags.Int("port", 0, "tiny agent port")
	refresh := flags.Int("refresh", 0, "refresh interval in seconds")

	if err := flags.Parse(args); err != nil {
		return config{}, err
	}
	if flags.NArg() != 0 {
		return config{}, fmt.Errorf("unexpected arguments: %v", flags.Args())
	}

	cfg := config{ip: "127.0.0.1", port: 8888, refresh: 5 * time.Second}
	path := *configPath
	if path == "" {
		path = "monitor.toml"
	}
	if _, err := os.Stat(path); err == nil {
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return config{}, fmt.Errorf("read config %q: %w", path, readErr)
		}
		var fromFile fileConfig
		if err := toml.Unmarshal(data, &fromFile); err !=
			nil {
			return config{}, fmt.Errorf("parse config %q: %w", path, err)
		}
		if err := applyFileConfig(&cfg, fromFile); err != nil {
			return config{}, fmt.Errorf("invalid config %q: %w", path, err)
		}
	} else if !os.IsNotExist(err) {
		return config{}, fmt.Errorf("access config %q: %w", path, err)
	} else if *configPath != "" {
		return config{}, fmt.Errorf("config file not found: %s", path)
	}

	if *ip != "" {
		cfg.ip = *ip
	}
	if *port != 0 {
		cfg.port = *port
	}
	if *refresh != 0 {
		cfg.refresh = time.Duration(*refresh) * time.Second
	}
	if err := validateConfig(cfg); err != nil {
		return config{}, err
	}
	return cfg, nil
}

func applyFileConfig(cfg *config, file fileConfig) error {
	if file.IP != "" {
		cfg.ip = file.IP
	}
	if file.Port != 0 {
		cfg.port = file.Port
	}
	if file.Refresh != 0 {
		cfg.refresh = time.Duration(file.Refresh) * time.Second
	}
	return nil
}

func validateConfig(cfg config) error {
	if cfg.ip == "" {
		return fmt.Errorf("IP address must not be empty")
	}
	if net.ParseIP(cfg.ip) == nil {
		return fmt.Errorf("invalid IP address %q", cfg.ip)
	}
	if cfg.port < 1 || cfg.port > 65535 {
		return fmt.Errorf("invalid port %d: must be between 1 and 65535", cfg.port)
	}
	if cfg.refresh < time.Second {
		return fmt.Errorf("invalid refresh interval %s: must be at least 1 second", cfg.refresh)
	}
	return nil
}

func (m model) Init() bubbletea.Cmd {
	return bubbletea.Batch(fetchCmd(m), tickCmd(m.config.refresh))
}

func (m model) Update(message bubbletea.Msg) (bubbletea.Model, bubbletea.Cmd) {
	switch msg := message.(type) {
	case bubbletea.KeyMsg:
		if msg.String() == "q" || msg.String() == "ctrl+c" {
			return m, bubbletea.Quit
		}
	case tickMsg:
		m.loading = m.info == nil
		return m, bubbletea.Batch(fetchCmd(m), tickCmd(m.config.refresh))
	case fetchedMsg:
		m.loading = false
		m.err = msg.err
		m.lastAt = msg.at
		if msg.err == nil {
			m.info = &msg.info
		}
	}

	switch msg := message.(type) {
	case bubbletea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
	}
	return m, nil
}

func fetchCmd(m model) bubbletea.Cmd {
	return func() bubbletea.Msg {
		endpoint := (&url.URL{
			Scheme: "http",
			Host:   net.JoinHostPort(m.config.ip, strconv.Itoa(m.config.port)),
			Path:   "/info",
		}).String()

		request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, endpoint, nil)
		if err != nil {
			return fetchedMsg{err: err, at: time.Now()}
		}
		response, err := m.client.Do(request)
		if err != nil {
			return fetchedMsg{err: err, at: time.Now()}
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			return fetchedMsg{err: fmt.Errorf("agent returned %s", response.Status), at: time.Now()}
		}

		var info infoResponse
		if err := json.NewDecoder(response.Body).Decode(&info); err != nil {
			return fetchedMsg{err: fmt.Errorf("decode response: %w", err), at: time.Now()}
		}
		return fetchedMsg{info: info, at: time.Now()}
	}
}

func tickCmd(refresh time.Duration) bubbletea.Cmd {
	return bubbletea.Tick(refresh, func(time.Time) bubbletea.Msg {
		return tickMsg(time.Now())
	})
}

func (m model) View() string {
	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("63"))
	labelStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	valueStyle := lipgloss.NewStyle().Bold(true)
	errorStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	okStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("42"))

	endpoint := net.JoinHostPort(m.config.ip, strconv.Itoa(m.config.port))
	header := titleStyle.Render("TINY AGENT MONITOR") +
		"  " + labelStyle.Render(endpoint) +
		"  " + labelStyle.Render(fmt.Sprintf("refresh %s", m.config.refresh))

	if m.err != nil {
		header += "\n" + errorStyle.Render("offline: "+m.err.Error())
	} else if m.lastAt.IsZero() && m.loading {
		header += "\n" + labelStyle.Render("connecting...")
	} else if m.lastAt.IsZero() {
		header += "\n" + errorStyle.Render("waiting for agent")
	} else {
		header += "\n" + okStyle.Render("connected") +
			labelStyle.Render("  last update "+m.lastAt.Format("15:04:05"))
	}

	if m.info == nil {
		return header + "\n\n" + labelStyle.Render("q quit")
	}

	info := m.info
	system := fmt.Sprintf(
		"%s\n%s %s\n%s %s\n%s %s",
		titleStyle.Render("SYSTEM"),
		labelStyle.Render("OS"), valueStyle.Render(info.OS),
		labelStyle.Render("Architecture"), valueStyle.Render(info.Architecture),
		labelStyle.Render("Go"), valueStyle.Render(info.GoVersion),
	)

	cpuBlock := fmt.Sprintf(
		"%s\n%s %s\n%s %s\n%s",
		titleStyle.Render("CPU"),
		labelStyle.Render("Cores"), valueStyle.Render(strconv.Itoa(info.CPU.Cores)),
		labelStyle.Render("Usage"), valueStyle.Render(fmt.Sprintf("%.2f%%", info.CPU.UsagePct)),
		usageMeter("CPU", info.CPU.UsagePct, 24),
	)

	memoryBlock := fmt.Sprintf(
		"%s\n%s %s\n%s %s\n%s %s\n%s %s\n%s",
		titleStyle.Render("MEMORY"),
		labelStyle.Render("Used"), valueStyle.Render(formatMB(info.Memory.UsedMB)),
		labelStyle.Render("Available"), valueStyle.Render(formatMB(info.Memory.AvailableMB)),
		labelStyle.Render("Free"), valueStyle.Render(formatMB(info.Memory.FreeMB)),
		labelStyle.Render("Usage"), valueStyle.Render(fmt.Sprintf("%.2f%%", info.Memory.UsagePct)),
		usageMeter("MEM", info.Memory.UsagePct, 24),
	)

	storageBlock := fmt.Sprintf(
		"%s\n%s %s\n%s %s\n%s %s\n%s %s\n%s",
		titleStyle.Render("STORAGE"),
		labelStyle.Render("Path"), valueStyle.Render(info.Storage.Path),
		labelStyle.Render("Used"), valueStyle.Render(formatGB(info.Storage.UsedGB)),
		labelStyle.Render("Free"), valueStyle.Render(formatGB(info.Storage.FreeGB)),
		labelStyle.Render("Usage"), valueStyle.Render(fmt.Sprintf("%.2f%%", info.Storage.UsagePct)),
		usageMeter("Disk", info.Storage.UsagePct, 24),
	)

	columnWidth := 36
	if m.width > 0 && m.width < columnWidth*2+4 {
		columnWidth = m.width
	}
	row := lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(columnWidth).Render(system+"\n\n"+cpuBlock),
		lipgloss.NewStyle().Width(columnWidth).Render(memoryBlock+"\n\n"+storageBlock),
	)

	return header + "\n\n" + row + "\n\n" + labelStyle.Render("q quit")
}

func formatMB(value float64) string {
	if value >= 1024 {
		return fmt.Sprintf("%.2f GB", value/1024)
	}
	return fmt.Sprintf("%.2f MB", value)
}

func formatGB(value float64) string {
	return fmt.Sprintf("%.2f GB", value)
}

func usageMeter(label string, usagePct float64, width int) string {
	if width < 8 {
		width = 8
	}
	if usagePct < 0 {
		usagePct = 0
	}
	if usagePct > 100 {
		usagePct = 100
	}

	filled := int(float64(width) * usagePct / 100)
	if usagePct > 0 && filled == 0 {
		filled = 1
	}
	if filled > width {
		filled = width
	}

	meterColor := "42"
	if usagePct >= 90 {
		meterColor = "196"
	} else if usagePct >= 70 {
		meterColor = "214"
	}

	filledStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(meterColor))
	emptyStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("238"))
	bar := filledStyle.Render(repeatRunes("█", filled)) +
		emptyStyle.Render(repeatRunes("░", width-filled))
	percentage := fmt.Sprintf("%5.1f%%", usagePct)

	return lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("245")).Render(label) +
		" " + bar + " " + lipgloss.NewStyle().Bold(true).Render(percentage)
}

func repeatRunes(value string, count int) string {
	if count <= 0 {
		return ""
	}
	result := make([]rune, 0, count)
	runeValue := []rune(value)[0]
	for range count {
		result = append(result, runeValue)
	}
	return string(result)
}
