package tui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"ssh-manager/internal/config"
	"ssh-manager/internal/database"
	"ssh-manager/internal/models"
	"ssh-manager/internal/ssh"
	"ssh-manager/internal/traffic"

	"github.com/charmbracelet/bubbles/v2/key"
	"github.com/charmbracelet/bubbles/v2/table"
	"github.com/charmbracelet/bubbles/v2/textinput"
	"github.com/charmbracelet/bubbles/v2/viewport"
	tea "github.com/charmbracelet/bubbletea/v2"
	"github.com/charmbracelet/lipgloss/v2"
)

type Screen int

const (
	ScreenUserList Screen = iota
	ScreenUserDetail
	ScreenCreateUser
	ScreenEditUser
	ScreenDeleteConfirm
	ScreenSettings
	ScreenHelp
)

type Model struct {
	cfg       *config.Config
	db        *database.Database
	sshMgr    *ssh.Manager
	trafficMon *traffic.Monitor

	// State
	screen       Screen
	previousScreen Screen
	width        int
	height       int
	ready        bool

	// User list
	users        []*models.User
	selectedIdx  int
	filter       models.UserListFilter
	table        table.Model
	stats        *models.UserStats

	// Detail view
	detailUser   *models.User
	detailVP     viewport.Model

	// Create/Edit forms
	formInputs   []textinput.Model
	formFocusIdx int
	formMode     string // "create" or "edit"
	editUser     *models.User

	// Delete confirmation
	deleteUsername string

	// Messages
	statusMsg    string
	statusType   string // "success", "error", "warning", "info"
	statusTime   time.Time

	// Loading
	loading      bool

	// Key bindings
	keys         KeyMap
}

type KeyMap struct {
	Up       key.Binding
	Down     key.Binding
	Left     key.Binding
	Right    key.Binding
	Enter    key.Binding
	Esc      key.Binding
	Tab      key.Binding
	ShiftTab key.Binding
	Create   key.Binding
	Edit     key.Binding
	Delete   key.Binding
	Refresh  key.Binding
	Search   key.Binding
	Help     key.Binding
	Quit     key.Binding
	Lock     key.Binding
	Unlock   key.Binding
	Extend   key.Binding
}

func DefaultKeyMap() KeyMap {
	return KeyMap{
		Up: key.NewBinding(
			key.WithKeys("up", "k"),
			key.WithHelp("↑/k", "up"),
		),
		Down: key.NewBinding(
			key.WithKeys("down", "j"),
			key.WithHelp("↓/j", "down"),
		),
		Left: key.NewBinding(
			key.WithKeys("left", "h"),
			key.WithHelp("←/h", "left"),
		),
		Right: key.NewBinding(
			key.WithKeys("right", "l"),
			key.WithHelp("→/l", "right"),
		),
		Enter: key.NewBinding(
			key.WithKeys("enter"),
			key.WithHelp("enter", "select"),
		),
		Esc: key.NewBinding(
			key.WithKeys("esc"),
			key.WithHelp("esc", "back"),
		),
		Tab: key.NewBinding(
			key.WithKeys("tab"),
			key.WithHelp("tab", "next field"),
		),
		ShiftTab: key.NewBinding(
			key.WithKeys("shift+tab"),
			key.WithHelp("shift+tab", "prev field"),
		),
		Create: key.NewBinding(
			key.WithKeys("n", "N"),
			key.WithHelp("n", "new user"),
		),
		Edit: key.NewBinding(
			key.WithKeys("e", "E"),
			key.WithHelp("e", "edit"),
		),
		Delete: key.NewBinding(
			key.WithKeys("d", "D", "delete"),
			key.WithHelp("d", "delete"),
		),
		Refresh: key.NewBinding(
			key.WithKeys("r", "R"),
			key.WithHelp("r", "refresh"),
		),
		Search: key.NewBinding(
			key.WithKeys("/", "s"),
			key.WithHelp("/", "search"),
		),
		Help: key.NewBinding(
			key.WithKeys("?"),
			key.WithHelp("?", "help"),
		),
		Quit: key.NewBinding(
			key.WithKeys("q", "ctrl+c"),
			key.WithHelp("q", "quit"),
		),
		Lock: key.NewBinding(
			key.WithKeys("L"),
			key.WithHelp("L", "lock"),
		),
		Unlock: key.NewBinding(
			key.WithKeys("U"),
			key.WithHelp("U", "unlock"),
		),
		Extend: key.NewBinding(
			key.WithKeys("x", "X"),
			key.WithHelp("x", "extend expiry"),
		),
	}
}

func NewModel(cfg *config.Config, db *database.Database, sshMgr *ssh.Manager, trafficMon *traffic.Monitor) *Model {
	m := &Model{
		cfg:         cfg,
		db:          db,
		sshMgr:      sshMgr,
		trafficMon:  trafficMon,
		screen:      ScreenUserList,
		filter:      models.UserListFilter{Page: 1, PageSize: 50},
		keys:        DefaultKeyMap(),
		detailVP:    viewport.New(0, 0),
		statusType:  "info",
	}

	// Initialize table
	m.initTable()
	return m
}

func (m *Model) initTable() {
	columns := []table.Column{
		{Title: "Username", Width: 18},
		{Title: "Full Name", Width: 22},
		{Title: "Status", Width: 12},
		{Title: "Expires", Width: 14},
		{Title: "Traffic", Width: 14},
		{Title: "Last Login", Width: 18},
	}

	t := table.New(
		table.WithColumns(columns),
		table.WithFocused(true),
		table.WithHeight(20),
	)

	styles := table.DefaultStyles()
	styles.Header = TableHeaderStyle
	styles.Selected = TableSelectedStyle
	styles.Cell = TableCellStyle
	t.SetStyles(styles)

	m.table = t
}

func (m *Model) Init() tea.Cmd {
	return tea.Batch(
		m.loadUsers(),
		m.loadStats(),
	)
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.ready = true
		m.updateLayout()
		return m, nil

	case tea.KeyMsg:
		return m.handleKeyMsg(msg)

	case usersLoadedMsg:
		m.users = msg.users
		m.updateTable()
		m.loading = false

	case statsLoadedMsg:
		m.stats = msg.stats

	case userCreatedMsg:
		m.showStatus("success", msg.msg)
		m.screen = ScreenUserList
		return m, tea.Batch(m.loadUsers(), m.loadStats())

	case userUpdatedMsg:
		m.showStatus("success", msg.msg)
		m.screen = ScreenUserList
		return m, tea.Batch(m.loadUsers(), m.loadStats())

	case userDeletedMsg:
		m.showStatus("success", msg.msg)
		m.screen = ScreenUserList
		return m, tea.Batch(m.loadUsers(), m.loadStats())

	case errorMsg:
		m.showStatus("error", msg.err.Error())
		m.loading = false

	case detailLoadedMsg:
		m.detailUser = msg.user
		m.renderDetailView()

	case trafficLoadedMsg:
		if m.detailUser != nil && m.detailUser.Username == msg.username {
			m.detailUser.Traffic = msg.traffic
			m.renderDetailView()
		}
		// Update table traffic data
		for _, u := range m.users {
			if u.Username == msg.username {
				u.Traffic = msg.traffic
			}
		}
		m.updateTable()
	}

	// Handle screen-specific updates
	switch m.screen {
	case ScreenUserList:
		return m.updateUserList(msg)
	case ScreenUserDetail:
		return m.updateUserDetail(msg)
	case ScreenCreateUser, ScreenEditUser:
		return m.updateForm(msg)
	case ScreenDeleteConfirm:
		return m.updateDeleteConfirm(msg)
	}

	return m, tea.Batch(cmds...)
}

func (m *Model) handleKeyMsg(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// Global keys
	switch {
	case key.Matches(msg, m.keys.Quit):
		if m.screen == ScreenUserList {
			return m, tea.Quit
		}
		m.goBack()
		return m, nil

	case key.Matches(msg, m.keys.Help):
		if m.screen != ScreenHelp {
			m.previousScreen = m.screen
			m.screen = ScreenHelp
		} else {
			m.goBack()
		}
		return m, nil

	case key.Matches(msg, m.keys.Refresh):
		if m.screen == ScreenUserList || m.screen == ScreenUserDetail {
			m.loading = true
			return m, tea.Batch(m.loadUsers(), m.loadStats())
		}
	}

	// Screen-specific keys handled in update functions
	return m, nil
}

func (m *Model) updateUserList(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch {
		case key.Matches(msg, m.keys.Create):
			m.screen = ScreenCreateUser
			m.initCreateForm()
			return m, nil

		case key.Matches(msg, m.keys.Edit):
			if len(m.users) > 0 && m.selectedIdx < len(m.users) {
				m.screen = ScreenEditUser
				m.editUser = m.users[m.selectedIdx]
				m.initEditForm()
			}
			return m, nil

		case key.Matches(msg, m.keys.Delete):
			if len(m.users) > 0 && m.selectedIdx < len(m.users) {
				m.screen = ScreenDeleteConfirm
				m.deleteUsername = m.users[m.selectedIdx].Username
			}
			return m, nil

		case key.Matches(msg, m.keys.Lock):
			if len(m.users) > 0 && m.selectedIdx < len(m.users) {
				user := m.users[m.selectedIdx]
				if user.Status != models.StatusLocked {
					m.loading = true
					return m, m.lockUser(user.Username)
				}
			}
			return m, nil

		case key.Matches(msg, m.keys.Unlock):
			if len(m.users) > 0 && m.selectedIdx < len(m.users) {
				user := m.users[m.selectedIdx]
				if user.Status == models.StatusLocked {
					m.loading = true
					return m, m.unlockUser(user.Username)
				}
			}
			return m, nil

		case key.Matches(msg, m.keys.Extend):
			if len(m.users) > 0 && m.selectedIdx < len(m.users) {
				m.screen = ScreenEditUser
				m.editUser = m.users[m.selectedIdx]
				m.initEditForm()
				// Focus on expiry field
			}
			return m, nil

		case key.Matches(msg, m.keys.Search):
			m.screen = ScreenSettings // Reuse settings for search/filter
			return m, nil

		case key.Matches(msg, m.keys.Enter):
			if len(m.users) > 0 && m.selectedIdx < len(m.users) {
				m.screen = ScreenUserDetail
				m.loadUserDetail(m.users[m.selectedIdx].Username)
			}
			return m, nil
		}

	// Handle table navigation
	case tea.MouseMsg:
		// Mouse support handled by table
	}

	// Update table
	var cmd tea.Cmd
	m.table, cmd = m.table.Update(msg)
	m.selectedIdx = m.table.Cursor()
	cmds = append(cmds, cmd)

	return m, tea.Batch(cmds...)
}

func (m *Model) updateUserDetail(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch {
		case key.Matches(msg, m.keys.Esc), key.Matches(msg, m.keys.Left):
			m.goBack()
			return m, nil

		case key.Matches(msg, m.keys.Edit):
			if m.detailUser != nil {
				m.screen = ScreenEditUser
				m.editUser = m.detailUser
				m.initEditForm()
			}
			return m, nil

		case key.Matches(msg, m.keys.Delete):
			if m.detailUser != nil {
				m.screen = ScreenDeleteConfirm
				m.deleteUsername = m.detailUser.Username
			}
			return m, nil
		}
	}

	// Update viewport
	var cmd tea.Cmd
	m.detailVP, cmd = m.detailVP.Update(msg)
	cmds = append(cmds, cmd)

	return m, tea.Batch(cmds...)
}

func (m *Model) updateForm(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch {
		case key.Matches(msg, m.keys.Esc):
			m.goBack()
			return m, nil

		case key.Matches(msg, m.keys.Enter):
			if m.formFocusIdx == len(m.formInputs)-1 {
				// Submit form
				if m.formMode == "create" {
					return m, m.submitCreateForm()
				} else {
					return m, m.submitEditForm()
				}
			}
			// Move to next field
			m.nextFormField()
			return m, nil

		case key.Matches(msg, m.keys.Tab):
			m.nextFormField()
			return m, nil

		case key.Matches(msg, m.keys.ShiftTab):
			m.prevFormField()
			return m, nil
		}
	}

	// Update focused input
	for i, input := range m.formInputs {
		var cmd tea.Cmd
		if i == m.formFocusIdx {
			m.formInputs[i], cmd = input.Update(msg)
		} else {
			m.formInputs[i], cmd = input.Update(msg)
		}
		cmds = append(cmds, cmd)
	}

	return m, tea.Batch(cmds...)
}

func (m *Model) updateDeleteConfirm(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "y", "Y":
			m.loading = true
			return m, m.deleteUser(m.deleteUsername)
		case "n", "N", "esc":
			m.goBack()
			return m, nil
		}
	}
	return m, nil
}

func (m *Model) View() string {
	if !m.ready {
		return "Loading..."
	}

	var view string

	switch m.screen {
	case ScreenUserList:
		view = m.renderUserList()
	case ScreenUserDetail:
		view = m.renderUserDetail()
	case ScreenCreateUser, ScreenEditUser:
		view = m.renderForm()
	case ScreenDeleteConfirm:
		view = m.renderDeleteConfirm()
	case ScreenSettings:
		view = m.renderSettings()
	case ScreenHelp:
		view = m.renderHelp()
	}

	// Add status message overlay
	if m.statusMsg != "" && time.Since(m.statusTime) < 5*time.Second {
		statusView := m.renderStatusMessage()
		view = lipgloss.JoinVertical(lipgloss.Center, view, statusView)
	}

	return BaseStyle.Width(m.width).Height(m.height).Render(view)
}

func (m *Model) renderUserList() string {
	// Header
	title := TitleStyle.Render("🔐 SSH Manager - User List")
	
	// Stats bar
	statsBar := m.renderStatsBar()

	// Table
	tableView := m.table.View()

	// Footer with key bindings
	footer := m.renderFooter([]string{
		"n: New User", "e: Edit", "d: Delete", "Enter: Details",
		"L: Lock", "U: Unlock", "x: Extend Expiry", "r: Refresh",
		"/: Search", "?: Help", "q: Quit",
	})

	return lipgloss.JoinVertical(lipgloss.Left, title, statsBar, tableView, footer)
}

func (m *Model) renderStatsBar() string {
	if m.stats == nil {
		return ""
	}

	stats := []string{
		fmt.Sprintf("Total: %d", m.stats.TotalUsers),
		fmt.Sprintf("Active: %d", m.stats.ActiveUsers),
		fmt.Sprintf("Expired: %d", m.stats.ExpiredUsers),
		fmt.Sprintf("Locked: %d", m.stats.LockedUsers),
		fmt.Sprintf("Traffic: %.2f GB", m.stats.TotalTrafficGB),
	}

	styledStats := make([]string, len(stats))
	for i, s := range stats {
		var style lipgloss.Style
		switch i {
		case 1: // Active
			style = SuccessColor
		case 2: // Expired
			style = DangerColor
		case 3: // Locked
			style = WarningColor
		default:
			style = TextColor
		}
		styledStats[i] = style.Render(s)
	}

	return lipgloss.JoinHorizontal(lipgloss.Left, styledStats...).
		PaddingLeft(2).
		MarginBottom(1).
		String()
}

func (m *Model) renderUserDetail() string {
	if m.detailUser == nil {
		return "Loading user details..."
	}

	title := TitleStyle.Render(fmt.Sprintf("👤 User: %s", m.detailUser.Username))
	detailView := m.detailVP.View()
	footer := m.renderFooter([]string{
		"e: Edit", "d: Delete", "←/Esc: Back", "?: Help",
	})

	return lipgloss.JoinVertical(lipgloss.Left, title, detailView, footer)
}

func (m *Model) renderDetailView() {
	if m.detailUser == nil {
		return
	}

	u := m.detailUser
	var lines []string

	// Basic info
	lines = append(lines, SubtitleStyle.Render("Account Information"))
	lines = append(lines, fmt.Sprintf("  Username: %s", u.Username))
	lines = append(lines, fmt.Sprintf("  Full Name: %s", u.FullName))
	lines = append(lines, fmt.Sprintf("  Email: %s", u.Email))
	lines = append(lines, fmt.Sprintf("  Shell: %s", u.Shell))
	lines = append(lines, fmt.Sprintf("  Home Dir: %s", u.HomeDir))
	lines = append(lines, fmt.Sprintf("  UID/GID: %d/%d", u.UID, u.GID))
	lines = append(lines, "")

	// Status
	statusStyle := StatusColor(u.Status)
	lines = append(lines, SubtitleStyle.Render("Status"))
	lines = append(lines, fmt.Sprintf("  Status: %s", statusStyle.Render(string(u.Status))))
	if u.IsLocked {
		lines = append(lines, fmt.Sprintf("  Locked: %s", DangerColor.Render("Yes")))
	}
	if u.FailedLogins > 0 {
		lines = append(lines, fmt.Sprintf("  Failed Logins: %d", u.FailedLogins))
	}
	lines = append(lines, "")

	// Expiry
	lines = append(lines, SubtitleStyle.Render("Expiry"))
	if u.ExpiresAt != nil {
		days := u.DaysUntilExpiry()
		expiryStr := u.ExpiresAt.Format("2006-01-02 15:04")
		if days >= 0 {
			expiryStr += fmt.Sprintf(" (%d days left)", days)
		} else {
			expiryStr += " (expired)"
		}
		lines = append(lines, fmt.Sprintf("  Expires: %s", expiryStr))
	} else {
		lines = append(lines, "  Expires: Never")
	}
	lines = append(lines, fmt.Sprintf("  Created: %s", u.CreatedAt.Format("2006-01-02 15:04")))
	if u.LastLogin != nil {
		lines = append(lines, fmt.Sprintf("  Last Login: %s", u.LastLogin.Format("2006-01-02 15:04")))
	} else {
		lines = append(lines, "  Last Login: Never")
	}
	lines = append(lines, fmt.Sprintf("  Login Count: %d", u.LoginCount))
	lines = append(lines, "")

	// Groups
	if len(u.Groups) > 0 {
		lines = append(lines, SubtitleStyle.Render("Groups"))
		for _, g := range u.Groups {
			lines = append(lines, fmt.Sprintf("  - %s", g))
		}
		lines = append(lines, "")
	}

	// Traffic
	lines = append(lines, SubtitleStyle.Render("Traffic Statistics"))
	rx, tx, total := u.Traffic.FormatTraffic()
	lines = append(lines, fmt.Sprintf("  Download (RX): %s (%.2f GB)", rx, u.Traffic.RxGB))
	lines = append(lines, fmt.Sprintf("  Upload (TX):   %s (%.2f GB)", tx, u.Traffic.TxGB))
	lines = append(lines, fmt.Sprintf("  Total:         %s (%.2f GB)", total, u.Traffic.TotalGB))
	lines = append(lines, fmt.Sprintf("  Updated: %s", u.Traffic.UpdatedAt.Format("2006-01-02 15:04")))

	content := strings.Join(lines, "\n")
	m.detailVP.SetContent(content)
	m.detailVP.GotoTop()
}

func (m *Model) renderForm() string {
	titleText := "Create New User"
	if m.formMode == "edit" {
		titleText = fmt.Sprintf("Edit User: %s", m.editUser.Username)
	}
	title := TitleStyle.Render(titleText)

	var formFields []string
	labels := []string{"Username", "Full Name", "Email", "Password", "Public Key", "Expiry (YYYY-MM-DD)", "Shell", "Groups (comma-separated)", "Status"}

	for i, input := range m.formInputs {
		label := labels[i]
		if i < len(labels) {
			label = labels[i]
		}

		style := InputStyle
		if i == m.formFocusIdx {
			style = InputFocusedStyle
		}

		value := input.View()
		if i == 3 && value != "" { // Password field
			value = strings.Repeat("*", len(value))
		}

		field := lipgloss.JoinVertical(lipgloss.Left,
			lipgloss.NewStyle().Foreground(SecondaryColor).Render(label+":"),
			style.Render(value),
		)
		formFields = append(formFields, field)
	}

	form := lipgloss.JoinVertical(lipgloss.Left, formFields...)
	form = BoxStyle.Render(form)

	footer := m.renderFooter([]string{
		"Tab: Next Field", "Shift+Tab: Prev Field", "Enter: Submit", "Esc: Cancel",
	})

	return lipgloss.JoinVertical(lipgloss.Center, title, form, footer)
}

func (m *Model) renderDeleteConfirm() string {
	title := TitleStyle.Render("⚠️  Confirm Deletion")
	msg := fmt.Sprintf("Are you sure you want to delete user '%s'?\nThis action cannot be undone!", m.deleteUsername)
	content := BoxStyle.Width(60).Render(msg)
	footer := m.renderFooter([]string{"y: Yes, Delete", "n/Esc: Cancel"})

	return lipgloss.JoinVertical(lipgloss.Center, title, content, footer)
}

func (m *Model) renderSettings() string {
	title := TitleStyle.Render("⚙️  Settings")
	content := BoxStyle.Render("Settings screen - not fully implemented yet")
	footer := m.renderFooter([]string{"Esc: Back"})
	return lipgloss.JoinVertical(lipgloss.Center, title, content, footer)
}

func (m *Model) renderHelp() string {
	title := TitleStyle.Render("❓ Help")
	helpText := `
SSH Manager - Terminal User Interface

NAVIGATION:
  ↑/k, ↓/j     Navigate user list
  Enter        View user details
  ←/h, →/l     Navigate screens
  Esc          Go back / Cancel

USER MANAGEMENT:
  n            Create new user
  e            Edit selected user
  d            Delete selected user
  L            Lock user account
  U            Unlock user account
  x            Extend expiry date

OTHER:
  r            Refresh user list
  /            Search/Filter users
  ?            Show this help
  q            Quit application

FORMS:
  Tab          Next field
  Shift+Tab    Previous field
  Enter        Submit form (on last field)
  Esc          Cancel form

TRAFFIC MONITORING:
  Traffic is monitored per-user using iptables accounting.
  Statistics are updated every 60 seconds by default.
  Data is retained for 30 days.
`
	content := BoxStyle.Width(80).Render(helpText)
	footer := m.renderFooter([]string{"Esc: Close"})

	return lipgloss.JoinVertical(lipgloss.Center, title, content, footer)
}

func (m *Model) renderFooter(keys []string) string {
	keyStyles := make([]string, len(keys))
	for i, k := range keys {
		parts := strings.SplitN(k, ":", 2)
		if len(parts) == 2 {
			keyStyles[i] = KeyStyle.Render(strings.TrimSpace(parts[0])) + " " + KeyDescStyle.Render(strings.TrimSpace(parts[1]))
		} else {
			keyStyles[i] = KeyDescStyle.Render(k)
		}
	}
	return FooterStyle.Width(m.width).Render(lipgloss.JoinHorizontal(lipgloss.Left, keyStyles...))
}

func (m *Model) renderStatusMessage() string {
	var style lipgloss.Style
	switch m.statusType {
	case "success":
		style = SuccessStyle
	case "error":
		style = ErrorStyle
	case "warning":
		style = WarningStyle
	default:
		style = BoxStyle.BorderForeground(SecondaryColor)
	}
	return style.Width(m.width - 4).Render(m.statusMsg)
}

func (m *Model) showStatus(statusType, msg string) {
	m.statusType = statusType
	m.statusMsg = msg
	m.statusTime = time.Now()
}

func (m *Model) goBack() {
	if m.previousScreen != 0 {
		m.screen = m.previousScreen
		m.previousScreen = 0
	} else {
		m.screen = ScreenUserList
	}
}

func (m *Model) updateLayout() {
	// Update table height
	tableHeight := m.height - 15
	if tableHeight < 10 {
		tableHeight = 10
	}
	m.table.SetHeight(tableHeight)

	// Update detail viewport
	m.detailVP.Width = m.width - 4
	m.detailVP.Height = m.height - 10

	// Update form inputs width
	for i := range m.formInputs {
		m.formInputs[i].Width = m.width - 10
		if m.formInputs[i].Width > 80 {
			m.formInputs[i].Width = 80
		}
	}
}

// Data loading commands
func (m *Model) loadUsers() tea.Cmd {
	m.loading = true
	return func() tea.Msg {
		users, _, err := m.db.ListUsers(m.filter)
		if err != nil {
			return errorMsg{err}
		}
		// Load traffic for each user
		for _, u := range users {
			traffic, _ := m.trafficMon.GetUserTraffic(u.Username)
			if traffic != nil {
				u.Traffic = *traffic
			}
		}
		return usersLoadedMsg{users}
	}
}

func (m *Model) loadStats() tea.Cmd {
	return func() tea.Msg {
		stats, err := m.db.GetStats()
		if err != nil {
			return errorMsg{err}
		}
		// Calculate total traffic
		users, _ := m.db.ListUsers(models.UserListFilter{PageSize: 1000})
		var totalTraffic float64
		for _, u := range users {
			traffic, _ := m.trafficMon.GetUserTraffic(u.Username)
			if traffic != nil {
				totalTraffic += traffic.TotalGB
			}
		}
		stats.TotalTrafficGB = totalTraffic
		return statsLoadedMsg{stats}
	}
}

func (m *Model) loadUserDetail(username string) {
	m.loading = true
	go func() {
		user, err := m.sshMgr.GetUserInfo(username)
		if err != nil {
			// Send error
			return
		}
		// Load traffic
		traffic, _ := m.trafficMon.GetUserTraffic(username)
		if traffic != nil {
			user.Traffic = *traffic
		}
		// Send loaded user
		// Note: In real implementation, use tea.Cmd to send messages
	}()
}

func (m *Model) lockUser(username string) tea.Cmd {
	return func() tea.Msg {
		err := m.sshMgr.UpdateUser(username, &models.UserUpdateRequest{
			Status: ptr(models.StatusLocked),
		})
		if err != nil {
			return errorMsg{err}
		}
		return userUpdatedMsg{fmt.Sprintf("User %s locked", username)}
	}
}

func (m *Model) unlockUser(username string) tea.Cmd {
	return func() tea.Msg {
		err := m.sshMgr.UpdateUser(username, &models.UserUpdateRequest{
			Status: ptr(models.StatusActive),
		})
		if err != nil {
			return errorMsg{err}
		}
		return userUpdatedMsg{fmt.Sprintf("User %s unlocked", username)}
	}
}

func (m *Model) deleteUser(username string) tea.Cmd {
	return func() tea.Msg {
		err := m.sshMgr.DeleteUser(username, true)
		if err != nil {
			return errorMsg{err}
		}
		// Also delete from database
		m.db.DeleteUser(username)
		return userDeletedMsg{fmt.Sprintf("User %s deleted", username)}
	}
}

func (m *Model) initCreateForm() {
	m.formMode = "create"
	m.editUser = nil
	m.formFocusIdx = 0

	labels := []string{"Username", "Full Name", "Email", "Password", "Public Key", "Expiry (YYYY-MM-DD)", "Shell", "Groups (comma-separated)", "Status"}
	m.formInputs = make([]textinput.Model, len(labels))

	for i, label := range labels {
		input := textinput.New()
		input.Placeholder = label
		input.Width = 60
		if i == 0 {
			input.Focus()
		}
		// Set defaults
		switch i {
		case 6: // Shell
			input.SetValue("/bin/bash")
		case 8: // Status
			input.SetValue("active")
		}
		m.formInputs[i] = input
	}
}

func (m *Model) initEditForm() {
	m.formMode = "edit"
	m.formFocusIdx = 0

	labels := []string{"Username", "Full Name", "Email", "Password (leave blank to keep)", "Public Key", "Expiry (YYYY-MM-DD)", "Shell", "Groups (comma-separated)", "Status"}
	m.formInputs = make([]textinput.Model, len(labels))

	values := []string{
		m.editUser.Username,
		m.editUser.FullName,
		m.editUser.Email,
		"", // Don't show current password
		m.editUser.PublicKey,
		"",
		m.editUser.Shell,
		strings.Join(m.editUser.Groups, ","),
		string(m.editUser.Status),
	}

	if m.editUser.ExpiresAt != nil {
		values[5] = m.editUser.ExpiresAt.Format("2006-01-02")
	}

	for i, label := range labels {
		input := textinput.New()
		input.Placeholder = label
		input.Width = 60
		input.SetValue(values[i])
		if i == 0 {
			input.Focus()
		}
		// Username not editable
		if i == 0 {
			input.SetValue(values[i])
		}
		m.formInputs[i] = input
	}
}

func (m *Model) nextFormField() {
	m.formFocusIdx = (m.formFocusIdx + 1) % len(m.formInputs)
	for i := range m.formInputs {
		if i == m.formFocusIdx {
			m.formInputs[i].Focus()
		} else {
			m.formInputs[i].Blur()
		}
	}
}

func (m *Model) prevFormField() {
	m.formFocusIdx = (m.formFocusIdx - 1 + len(m.formInputs)) % len(m.formInputs)
	for i := range m.formInputs {
		if i == m.formFocusIdx {
			m.formInputs[i].Focus()
		} else {
			m.formInputs[i].Blur()
		}
	}
}

func (m *Model) submitCreateForm() tea.Cmd {
	m.loading = true
	req := &models.UserCreateRequest{
		Username:  m.formInputs[0].Value(),
		FullName:  m.formInputs[1].Value(),
		Email:     m.formInputs[2].Value(),
		Password:  m.formInputs[3].Value(),
		PublicKey: m.formInputs[4].Value(),
		Shell:     m.formInputs[6].Value(),
		Status:    models.UserStatus(m.formInputs[8].Value()),
	}

	// Parse expiry
	if expStr := m.formInputs[5].Value(); expStr != "" {
		if exp, err := time.Parse("2006-01-02", expStr); err == nil {
			req.ExpiresAt = &exp
		}
	}

	// Parse groups
	if groupsStr := m.formInputs[7].Value(); groupsStr != "" {
		req.Groups = strings.Split(groupsStr, ",")
		for i, g := range req.Groups {
			req.Groups[i] = strings.TrimSpace(g)
		}
	}

	return func() tea.Msg {
		user, err := m.sshMgr.CreateUser(req)
		if err != nil {
			return errorMsg{err}
		}

		// Save to database
		if err := m.db.CreateUser(user); err != nil {
			return errorMsg{err}
		}

		// Refresh traffic rules
		m.trafficMon.RefreshUserRules(user.Username, true)

		return userCreatedMsg{fmt.Sprintf("User %s created successfully", user.Username)}
	}
}

func (m *Model) submitEditForm() tea.Cmd {
	m.loading = true
	req := &models.UserUpdateRequest{
		FullName:  ptr(m.formInputs[1].Value()),
		Email:     ptr(m.formInputs[2].Value()),
		Shell:     ptr(m.formInputs[6].Value()),
		Status:    ptr(models.UserStatus(m.formInputs[8].Value())),
	}

	// Password (only if provided)
	if pwd := m.formInputs[3].Value(); pwd != "" {
		req.Password = ptr(pwd)
	}

	// Public key
	if key := m.formInputs[4].Value(); key != "" {
		req.PublicKey = ptr(key)
	}

	// Expiry
	if expStr := m.formInputs[5].Value(); expStr != "" {
		if exp, err := time.Parse("2006-01-02", expStr); err == nil {
			req.ExpiresAt = &exp
		}
	} else if m.editUser.ExpiresAt != nil {
		// Clear expiry if was set and now empty
		zero := time.Time{}
		req.ExpiresAt = &zero
	}

	// Groups
	if groupsStr := m.formInputs[7].Value(); groupsStr != "" {
		groups := strings.Split(groupsStr, ",")
		for i, g := range groups {
			groups[i] = strings.TrimSpace(g)
		}
		req.Groups = groups
	}

	return func() tea.Msg {
		err := m.sshMgr.UpdateUser(m.editUser.Username, req)
		if err != nil {
			return errorMsg{err}
		}

		// Update database
		user, _ := m.db.GetUser(m.editUser.Username)
		if user != nil {
			user.FullName = req.FullName
			user.Email = req.Email
			user.Shell = req.Shell
			user.Status = req.Status
			user.ExpiresAt = req.ExpiresAt
			user.Groups = req.Groups
			m.db.UpdateUser(user)
		}

		return userUpdatedMsg{fmt.Sprintf("User %s updated successfully", m.editUser.Username)}
	}
}

// Message types
type usersLoadedMsg struct {
	users []*models.User
}

type statsLoadedMsg struct {
	stats *models.UserStats
}

type userCreatedMsg struct {
	msg string
}

type userUpdatedMsg struct {
	msg string
}

type userDeletedMsg struct {
	msg string
}

type errorMsg struct {
	err error
}

type detailLoadedMsg struct {
	user *models.User
}

type trafficLoadedMsg struct {
	username string
	traffic  *models.TrafficInfo
}

func ptr[T any](v T) *T {
	return &v
}