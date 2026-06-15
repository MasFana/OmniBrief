package main

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"
)

// ─── App states ───────────────────────────────────────────────────────────────

type AppState int

const (
	StateSelecting      AppState = iota
	StateScraping
	StateThinking
	StateViewing
	StateAddingEndpoint
)

// ─── List item ────────────────────────────────────────────────────────────────

type endpointItem struct {
	url      string
	title    string
	selected bool
}

func (i endpointItem) Title() string {
	prefix := " "
	if i.selected {
		prefix = "✓"
	}
	return fmt.Sprintf("[%s] %s", prefix, i.title)
}
func (i endpointItem) Description() string { return i.url }
func (i endpointItem) FilterValue() string  { return i.title }

// ─── Model ────────────────────────────────────────────────────────────────────

type model struct {
	state           AppState
	list            list.Model
	spinner         spinner.Model
	viewport        viewport.Model
	helpViewport    viewport.Model
	textInput       textinput.Model
	err             error
	warnings        []string
	scrapedText     string
	summaryMarkdown string
	renderedContent string
	config          *Config
	width           int
	height          int
	ready           bool
	scrapeProgress  string
	showHelp        bool
	exportMsg       string
	progressCh      chan ProgressMsg
	streamCh        chan StreamChunkMsg
}

// ─── Initial model ────────────────────────────────────────────────────────────

func initialModel(cfg *Config) model {
	items := buildItems(cfg.Endpoints)

	delegate := list.NewDefaultDelegate()
	delegate.Styles.SelectedTitle = delegate.Styles.SelectedTitle.
		Foreground(lipgloss.Color("212")).
		BorderLeft(true).
		BorderLeftForeground(lipgloss.Color("212"))
	delegate.Styles.SelectedDesc = delegate.Styles.SelectedDesc.
		Foreground(lipgloss.Color("250"))

	l := list.New(items, delegate, 0, 0)
	l.Title = "Pilih endpoint untuk di-scrape"
	l.SetShowHelp(false) // digantikan oleh overlay bantuan kustom
	l.SetFilteringEnabled(false)
	l.DisableQuitKeybindings()
	l.Styles.Title = l.Styles.Title.
		Foreground(lipgloss.Color("212")).
		Bold(true)

	s := spinner.New()
	s.Style = SpinnerStyle

	ti := textinput.New()
	ti.Placeholder = "https://example.com/feed"
	ti.CharLimit = 512
	ti.Width = 60

	// Pre-initialise the viewport with sensible dimensions so content is
	// never lost even if WindowSizeMsg is delayed.
	vp := viewport.New(80, 20)
	hvp := viewport.New(80, 20)

	return model{
		state:        StateSelecting,
		list:         l,
		spinner:      s,
		viewport:     vp,
		helpViewport: hvp,
		textInput:    ti,
		config:       cfg,
	}
}

func buildItems(endpoints []string) []list.Item {
	items := make([]list.Item, len(endpoints))
	for i, ep := range endpoints {
		items[i] = endpointItem{url: ep, title: shortenTitle(ep), selected: true}
	}
	return items
}

// ─── Init ─────────────────────────────────────────────────────────────────────

func (m model) Init() tea.Cmd {
	return m.spinner.Tick
}

// ─── Update ───────────────────────────────────────────────────────────────────

// ─── Update ───────────────────────────────────────────────────────────────────

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	nextModel, cmd := m.updateInternal(msg)
	return nextModel.recalculateSizes(), cmd
}

func (m model) updateInternal(msg tea.Msg) (model, tea.Cmd) {
	switch msg := msg.(type) {

	// ── Window resize ─────────────────────────────────────────────────────────
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.ready = true
		return m, nil

	// ── Keyboard ─────────────────────────────────────────────────────────────
	case tea.KeyMsg:
		// Global: ? menampilkan/menyembunyikan overlay bantuan di semua state kecuali input teks.
		if msg.String() == "?" && m.state != StateAddingEndpoint {
			m.showHelp = !m.showHelp
			return m, nil
		}
		// Saat bantuan ditampilkan, hanya keluar atau ? yang diproses.
		if m.showHelp {
			switch msg.String() {
			case "ctrl+c", "q":
				return m, tea.Quit
			case "esc", "r":
				m.showHelp = false
				return m, nil
			default:
				var cmd tea.Cmd
				m.helpViewport, cmd = m.helpViewport.Update(msg)
				return m, cmd
			}
		}

		switch m.state {
		case StateSelecting:
			return m.updateSelecting(msg)
		case StateAddingEndpoint:
			return m.updateAddingEndpoint(msg)
		case StateViewing:
			return m.updateViewing(msg)
		default: // StateScraping, StateThinking
			switch msg.String() {
			case "ctrl+c", "q":
				return m, tea.Quit
			}
		}

	// ── Scraping progress ─────────────────────────────────────────────────────
	case ProgressMsg:
		icon := "✓"
		if msg.Failed {
			icon = "✗"
		}
		m.scrapeProgress = fmt.Sprintf(
			"%s Diambil %d/%d — %s",
			icon, msg.Fetched, msg.Total, shortenTitle(msg.URL),
		)
		return m, WaitForProgress(m.progressCh)

	case progressDoneMsg:
		// All goroutines finished; the ScrapingCompleteMsg will arrive next.
		return m, nil

	// ── Scraping complete ─────────────────────────────────────────────────────
	case ScrapingCompleteMsg:
		m.scrapedText = msg.Text
		m.warnings = msg.Warnings
		m.state = StateThinking
		m.scrapeProgress = ""

		apiKey := GetAPIKey(m.config)
		if apiKey == "" {
			m.err = fmt.Errorf("GEMINI_API_KEY belum diatur")
			m.state = StateSelecting
			return m, nil
		}

		// Create the streaming channel and kick off both the producer goroutine
		// and the first consumer command.
		m.streamCh = make(chan StreamChunkMsg, 64)
		return m, tea.Batch(
			SummarizeStreamCmd(m.scrapedText, apiKey, m.config.Model, m.streamCh),
			WaitForChunk(m.streamCh),
			m.spinner.Tick,
		)

	// ── Streaming started (no-op; WaitForChunk is already running) ───────────
	case SummaryStreamingMsg:
		return m, nil

	// ── Streaming chunk ───────────────────────────────────────────────────────
	case StreamChunkMsg:
		if msg.Err != nil {
			m.err = msg.Err
			m.state = StateSelecting
			return m, nil
		}
		if msg.Done {
			if m.summaryMarkdown == "" {
				m.err = fmt.Errorf("Gemini mengembalikan respons kosong")
				m.state = StateSelecting
				return m, nil
			}
			m.state = StateViewing
			return m, nil
		}
		// Accumulate chunk and request the next one.
		m.summaryMarkdown += msg.Chunk
		return m, WaitForChunk(m.streamCh)

	// ── Export complete ───────────────────────────────────────────────────────
	case ExportCompleteMsg:
		m.exportMsg = fmt.Sprintf("✓ Tersimpan → %s", msg.Path)
		return m, nil

	// ── Error ─────────────────────────────────────────────────────────────────
	case ErrMsg:
		m.err = msg.Err
		m.state = StateSelecting
		return m, nil

	// ── Spinner tick ──────────────────────────────────────────────────────────
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd
	}

	return m, nil
}

// ─── State-specific update helpers ───────────────────────────────────────────

func (m model) updateSelecting(msg tea.KeyMsg) (model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c", "q":
		return m, tea.Quit

	case " ":
		idx := m.list.Index()
		items := m.list.Items()
		if idx >= 0 && idx < len(items) {
			if item, ok := items[idx].(endpointItem); ok {
				item.selected = !item.selected
				cmd := m.list.SetItem(idx, item)
				return m, cmd
			}
		}
		return m, nil

	case "a":
		m.state = StateAddingEndpoint
		m.textInput.SetValue("")
		m.textInput.Focus()
		return m, textinput.Blink

	case "d", "delete":
		idx := m.list.Index()
		items := m.list.Items()
		if len(items) == 0 || idx < 0 || idx >= len(items) {
			return m, nil
		}
		// Buat slice baru untuk menghindari mutasi in-place
		newItems := make([]list.Item, 0, len(items)-1)
		newItems = append(newItems, items[:idx]...)
		newItems = append(newItems, items[idx+1:]...)
		
		cmd := m.list.SetItems(newItems)
		m.config.Endpoints = extractEndpoints(newItems)
		// Save asynchronously so the UI isn't blocked.
		go func() { _ = SaveConfig(m.config) }()
		return m, cmd

	case "enter":
		selected := getSelectedURLs(m.list.Items())
		if len(selected) == 0 {
			m.err = fmt.Errorf("tidak ada endpoint yang dipilih — tekan Spasi untuk memilih")
			return m, nil
		}
		m.err = nil
		m.warnings = nil
		m.state = StateScraping
		m.scrapedText = ""
		m.summaryMarkdown = ""
		m.renderedContent = ""
		m.scrapeProgress = ""
		m.exportMsg = ""

		// Buffered channel with one slot per URL ensures goroutines never block.
		m.progressCh = make(chan ProgressMsg, len(selected))
		return m, tea.Batch(
			ScrapeUrlsCmd(selected, m.config.MaxBodyBytes, m.progressCh),
			WaitForProgress(m.progressCh),
			m.spinner.Tick,
		)

	default:
		var cmd tea.Cmd
		m.list, cmd = m.list.Update(msg)
		return m, cmd
	}
}

func (m model) updateAddingEndpoint(msg tea.KeyMsg) (model, tea.Cmd) {
	switch msg.String() {
	case "enter":
		rawURL := strings.TrimSpace(m.textInput.Value())
		var cmd tea.Cmd
		if rawURL != "" {
			// Auto-prepend https:// if the user omitted a scheme.
			if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
				rawURL = "https://" + rawURL
			}
			items := m.list.Items()
			newItems := make([]list.Item, len(items))
			copy(newItems, items)
			newItems = append(newItems, endpointItem{
				url:      rawURL,
				title:    shortenTitle(rawURL),
				selected: true,
			})
			cmd = m.list.SetItems(newItems)
			m.config.Endpoints = extractEndpoints(newItems)
			go func() { _ = SaveConfig(m.config) }()
		}
		m.state = StateSelecting
		m.textInput.Blur()
		return m, cmd

	case "esc":
		m.state = StateSelecting
		m.textInput.Blur()
		return m, nil

	default:
		var cmd tea.Cmd
		m.textInput, cmd = m.textInput.Update(msg)
		return m, cmd
	}
}

func (m model) updateViewing(msg tea.KeyMsg) (model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c", "q":
		return m, tea.Quit

	case "r", "R":
		m.state = StateSelecting
		m.err = nil
		m.summaryMarkdown = ""
		m.renderedContent = ""
		m.scrapedText = ""  // BUG 12 fix: clear stale scraped text
		m.exportMsg = ""
		m.warnings = nil
		return m, nil

	case "esc":
		m.state = StateSelecting
		m.err = nil
		return m, nil

	case "s", "S":
		if m.summaryMarkdown != "" {
			return m, ExportCmd(m.summaryMarkdown)
		}
		return m, nil

	default:
		var cmd tea.Cmd
		m.viewport, cmd = m.viewport.Update(msg)
		return m, cmd
	}
}

func renderMarkdown(markdown string, width int) (string, error) {
	if width < 10 {
		width = 10
	}
	r, err := glamour.NewTermRenderer(
		glamour.WithStandardStyle("dark"),
		glamour.WithWordWrap(width),
	)
	if err != nil {
		return "", err
	}
	return r.Render(markdown)
}

func (m model) recalculateSizes() model {
	if m.width == 0 || m.height == 0 {
		return m
	}

	// 1. Update help viewport content and dimensions
	m.helpViewport.Width = m.width
	m.helpViewport.Height = m.height
	var hb strings.Builder
	hb.WriteString(AppTitleStyle.Width(m.width - 4).Render("📋 OmniBrief — Pintasan Keyboard"))
	hb.WriteString("\n\n")
	hb.WriteString(InfoStyle.Width(m.width - 4).Render(strings.Join([]string{
		"  ── Layar Pemilihan ───────────────────────────────────",
		"  ↑ / ↓          Navigasi daftar endpoint",
		"  Spasi           Pilih / batalkan pilihan endpoint",
		"  Enter           Mulai scraping endpoint yang dipilih",
		"  a               Tambah endpoint baru (otomatis disimpan ke config.yaml)",
		"  d / Delete      Hapus endpoint saat ini (otomatis disimpan ke config.yaml)",
		"  q / Ctrl+C      Keluar",
		"",
		"  ── Layar Ringkasan ───────────────────────────────────",
		"  ↑ / ↓          Gulir ringkasan",
		"  PgUp / PgDn    Halaman atas / bawah",
		"  g / G           Lompat ke atas / bawah",
		"  s               Ekspor ringkasan sebagai Markdown ke Desktop",
		"  r / Esc         Kembali ke pemilihan endpoint",
		"  q / Ctrl+C      Keluar",
		"",
		"  ── Global ────────────────────────────────────────────",
		"  ?               Tampilkan/sembunyikan overlay bantuan ini",
	}, "\n")))
	hb.WriteString("\n\n")
	hb.WriteString(HelpStyle.Width(m.width - 4).Render("Tekan ? untuk menutup"))
	m.helpViewport.SetContent(hb.String())

	// 2. State-specific sizing
	switch m.state {
	case StateSelecting:
		var headerBuilder strings.Builder
		headerBuilder.WriteString(AppTitleStyle.Width(m.width - 4).Render("📋 OmniBrief — Peringkas Konten Harian"))
		headerBuilder.WriteString("\n")
		if m.err != nil {
			headerBuilder.WriteString(ErrorStyle.Width(m.width - 4).Render(fmt.Sprintf("✗ %v", m.err)))
			headerBuilder.WriteString("\n")
		}
		headerBuilder.WriteString(StatusStyle.Width(m.width - 4).Render(
			"↑/↓ navigasi  Spasi pilih  Enter mulai  a tambah  d hapus  ? bantuan  q keluar",
		))
		headerBuilder.WriteString("\n")

		headerHeight := lipgloss.Height(headerBuilder.String())
		contentHeight := m.height - headerHeight
		if contentHeight < 5 {
			contentHeight = 5
		}
		m.list.SetWidth(m.width)
		m.list.SetHeight(contentHeight)

	case StateAddingEndpoint:
		tiWidth := m.width - 8
		if tiWidth < 20 {
			tiWidth = 20
		}
		m.textInput.Width = tiWidth

	case StateViewing:
		var headerBuilder strings.Builder
		headerBuilder.WriteString(AppTitleStyle.Width(m.width - 4).Render("📋 OmniBrief — Ringkasan"))
		headerBuilder.WriteString("\n")
		if len(m.warnings) > 0 {
			headerBuilder.WriteString(WarningStyle.Width(m.width - 4).Render(fmt.Sprintf(
				"⚠ %d endpoint gagal — hasil parsial ditampilkan", len(m.warnings),
			)))
			headerBuilder.WriteString("\n")
		}
		if m.exportMsg != "" {
			headerBuilder.WriteString(SuccessStyle.Width(m.width - 4).Render(m.exportMsg))
			headerBuilder.WriteString("\n")
		}

		var footerBuilder strings.Builder
		footerBuilder.WriteString("\n")
		footerBuilder.WriteString(HelpStyle.Width(m.width - 4).Render(
			"↑/↓ gulir  PgUp/PgDn halaman  g/G atas/bawah  s simpan  r ulangi  ? bantuan  q keluar",
		))

		headerHeight := lipgloss.Height(headerBuilder.String())
		footerHeight := lipgloss.Height(footerBuilder.String())
		contentHeight := m.height - headerHeight - footerHeight
		if contentHeight < 5 {
			contentHeight = 5
		}

		m.viewport.Width = m.width - 4
		m.viewport.Height = contentHeight

		if m.summaryMarkdown != "" {
			wrapWidth := m.viewport.Width - 4
			if wrapWidth < 20 {
				wrapWidth = 20
			}
			rendered, err := renderMarkdown(m.summaryMarkdown, wrapWidth)
			if err == nil {
				m.renderedContent = rendered
				m.viewport.SetContent(rendered)
			} else {
				m.viewport.SetContent(fmt.Sprintf("Error rendering markdown: %v\n\nRaw:\n%s", err, m.summaryMarkdown))
			}
		}
	}
	return m
}

// ─── Helpers ──────────────────────────────────────────────────────────────────

func getSelectedURLs(items []list.Item) []string {
	var urls []string
	for _, item := range items {
		if ep, ok := item.(endpointItem); ok && ep.selected {
			urls = append(urls, ep.url)
		}
	}
	return urls
}

func extractEndpoints(items []list.Item) []string {
	eps := make([]string, 0, len(items))
	for _, item := range items {
		if ep, ok := item.(endpointItem); ok {
			eps = append(eps, ep.url)
		}
	}
	return eps
}

func shortenTitle(url string) string {
	u := strings.TrimPrefix(url, "https://")
	u = strings.TrimPrefix(u, "http://")
	u = strings.TrimSuffix(u, "/")
	parts := strings.Split(u, "/")
	if len(parts) > 0 {
		return parts[0]
	}
	return u
}

// ─── View ─────────────────────────────────────────────────────────────────────

func (m model) View() string {
	if m.showHelp {
		return m.helpView()
	}
	switch m.state {
	case StateSelecting:
		return m.selectingView()
	case StateAddingEndpoint:
		return m.addingEndpointView()
	case StateScraping:
		return m.scrapingView()
	case StateThinking:
		return m.thinkingView()
	case StateViewing:
		return m.viewingView()
	default:
		return "unknown state"
	}
}

// ─── Individual views ─────────────────────────────────────────────────────────

func (m model) selectingView() string {
	var b strings.Builder
	titleWidth := m.width - 4
	if titleWidth < 10 {
		titleWidth = 10
	}
	b.WriteString(AppTitleStyle.Width(titleWidth).Render("📋 OmniBrief — Peringkas Konten Harian"))
	b.WriteString("\n")

	if m.err != nil {
		b.WriteString(ErrorStyle.Width(titleWidth).Render(fmt.Sprintf("✗ %v", m.err)))
		b.WriteString("\n")
	}

	b.WriteString(StatusStyle.Width(titleWidth).Render(
		"↑/↓ navigasi  Spasi pilih  Enter mulai  a tambah  d hapus  ? bantuan  q keluar",
	))
	b.WriteString("\n")
	b.WriteString(m.list.View())
	return b.String()
}

func (m model) addingEndpointView() string {
	var b strings.Builder
	titleWidth := m.width - 4
	if titleWidth < 10 {
		titleWidth = 10
	}
	b.WriteString(AppTitleStyle.Width(titleWidth).Render("📋 OmniBrief — Tambah Endpoint"))
	b.WriteString("\n\n")
	b.WriteString(InfoStyle.Width(titleWidth).Render("Masukkan URL (Enter untuk konfirmasi, Esc untuk batal):"))
	b.WriteString("\n\n  ")
	b.WriteString(InputStyle.Render(m.textInput.View()))
	b.WriteString("\n")
	return b.String()
}

func (m model) scrapingView() string {
	var b strings.Builder
	titleWidth := m.width - 4
	if titleWidth < 10 {
		titleWidth = 10
	}
	b.WriteString(AppTitleStyle.Width(titleWidth).Render("📋 OmniBrief — Mengambil Data..."))
	b.WriteString("\n\n    ")
	b.WriteString(SpinnerStyle.Render(m.spinner.View()))
	b.WriteString(InfoStyle.Width(titleWidth).Render("Mengambil endpoint yang dipilih..."))
	b.WriteString("\n")
	if m.scrapeProgress != "" {
		b.WriteString(ProgressStyle.Width(titleWidth).Render("  " + m.scrapeProgress))
		b.WriteString("\n")
	}
	b.WriteString(HelpStyle.Width(titleWidth).Render("Tekan q atau ctrl+c untuk keluar"))
	return b.String()
}

func (m model) thinkingView() string {
	var b strings.Builder
	titleWidth := m.width - 4
	if titleWidth < 10 {
		titleWidth = 10
	}
	b.WriteString(AppTitleStyle.Width(titleWidth).Render("📋 OmniBrief — Merangkum..."))
	b.WriteString("\n\n    ")
	b.WriteString(SpinnerStyle.Render(m.spinner.View()))
	b.WriteString(InfoStyle.Width(titleWidth).Render(fmt.Sprintf("Membuat ringkasan dengan %s...", m.config.Model)))
	b.WriteString("\n")

	if m.summaryMarkdown != "" {
		lines := strings.Count(m.summaryMarkdown, "\n")
		b.WriteString(ProgressStyle.Width(titleWidth).Render(fmt.Sprintf("  ↳ Sudah diterima %d baris…", lines)))
		b.WriteString("\n")
	}
	if len(m.warnings) > 0 {
		b.WriteString(WarningStyle.Width(titleWidth).Render(fmt.Sprintf(
			"  ⚠ %d endpoint gagal (hasil parsial ditampilkan)", len(m.warnings),
		)))
		b.WriteString("\n")
	}
	b.WriteString(HelpStyle.Width(titleWidth).Render("Tekan q atau ctrl+c untuk keluar"))
	return b.String()
}

func (m model) viewingView() string {
	var b strings.Builder
	titleWidth := m.width - 4
	if titleWidth < 10 {
		titleWidth = 10
	}
	b.WriteString(AppTitleStyle.Width(titleWidth).Render("📋 OmniBrief — Ringkasan"))
	b.WriteString("\n")

	if len(m.warnings) > 0 {
		b.WriteString(WarningStyle.Width(titleWidth).Render(fmt.Sprintf(
			"⚠ %d endpoint gagal — hasil parsial ditampilkan", len(m.warnings),
		)))
		b.WriteString("\n")
	}
	if m.exportMsg != "" {
		b.WriteString(SuccessStyle.Width(titleWidth).Render(m.exportMsg))
		b.WriteString("\n")
	}
	if !m.ready {
		b.WriteString(InfoStyle.Width(titleWidth).Render("Memuat tampilan…"))
		return b.String()
	}
	b.WriteString(m.viewport.View())
	b.WriteString("\n")
	b.WriteString(HelpStyle.Width(titleWidth).Render(
		"↑/↓ gulir  PgUp/PgDn halaman  g/G atas/bawah  s simpan  r ulangi  ? bantuan  q keluar",
	))
	return b.String()
}

func (m model) helpView() string {
	return m.helpViewport.View()
}
