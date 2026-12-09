package tui

import (
	"ssh-manager/internal/models"

	"github.com/charmbracelet/lipgloss/v2"
)

var (
	// Colors
	PrimaryColor   = lipgloss.Color("#7C3AED") // Purple
	SecondaryColor = lipgloss.Color("#06B6D4") // Cyan
	SuccessColor   = lipgloss.Color("#10B981") // Green
	WarningColor   = lipgloss.Color("#F59E0B") // Amber
	DangerColor    = lipgloss.Color("#EF4444") // Red
	MutedColor     = lipgloss.Color("#6B7280") // Gray
	BackgroundColor = lipgloss.Color("#1F2937") // Dark gray
	SurfaceColor   = lipgloss.Color("#374151") // Lighter gray
	TextColor      = lipgloss.Color("#F9FAFB") // Almost white
	SubtleTextColor = lipgloss.Color("#9CA3AF") // Light gray

	// Base styles
	BaseStyle = lipgloss.NewStyle().
		Foreground(TextColor).
		Background(BackgroundColor)

	// Title styles
	TitleStyle = lipgloss.NewStyle().
		Foreground(PrimaryColor).
		Bold(true).
		Padding(0, 1)

	SubtitleStyle = lipgloss.NewStyle().
		Foreground(SecondaryColor).
		Bold(true)

	// Box styles
	BoxStyle = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(PrimaryColor).
		Padding(1, 2).
		Background(SurfaceColor)

	InnerBoxStyle = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(SecondaryColor).
		Padding(1).
		Background(BackgroundColor)

	// Table styles
	TableHeaderStyle = lipgloss.NewStyle().
		Foreground(TextColor).
		Background(PrimaryColor).
		Bold(true).
		Padding(0, 1)

	TableCellStyle = lipgloss.NewStyle().
		Foreground(TextColor).
		Padding(0, 1)

	TableSelectedStyle = lipgloss.NewStyle().
		Foreground(BackgroundColor).
		Background(PrimaryColor).
		Bold(true).
		Padding(0, 1)

	// Status styles
	StatusActiveStyle = lipgloss.NewStyle().
		Foreground(SuccessColor).
		Bold(true)

	StatusExpiredStyle = lipgloss.NewStyle().
		Foreground(DangerColor).
		Bold(true)

	StatusLockedStyle = lipgloss.NewStyle().
		Foreground(WarningColor).
		Bold(true)

	StatusDisabledStyle = lipgloss.NewStyle().
		Foreground(MutedColor).
		Bold(true)

	StatusPendingStyle = lipgloss.NewStyle().
		Foreground(SecondaryColor).
		Bold(true)

	// Input styles
	InputStyle = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(SecondaryColor).
		Padding(0, 1).
		Background(SurfaceColor).
		Foreground(TextColor)

	InputFocusedStyle = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(PrimaryColor).
		Padding(0, 1).
		Background(SurfaceColor).
		Foreground(TextColor)

	// Button styles
	ButtonStyle = lipgloss.NewStyle().
		Foreground(TextColor).
		Background(PrimaryColor).
		Padding(0, 2).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(PrimaryColor)

	ButtonSecondaryStyle = lipgloss.NewStyle().
		Foreground(TextColor).
		Background(SurfaceColor).
		Padding(0, 2).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(MutedColor)

	ButtonDangerStyle = lipgloss.NewStyle().
		Foreground(TextColor).
		Background(DangerColor).
		Padding(0, 2).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(DangerColor)

	// Help styles
	HelpStyle = lipgloss.NewStyle().
		Foreground(SubtleTextColor).
		Italic(true)

	// Error/Success message styles
	ErrorStyle = lipgloss.NewStyle().
		Foreground(DangerColor).
		Bold(true).
		Padding(1, 2).
		Background(lipgloss.Color("#7F1D1D")).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(DangerColor)

	SuccessStyle = lipgloss.NewStyle().
		Foreground(SuccessColor).
		Bold(true).
		Padding(1, 2).
		Background(lipgloss.Color("#064E3B")).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(SuccessColor)

	WarningStyle = lipgloss.NewStyle().
		Foreground(WarningColor).
		Bold(true).
		Padding(1, 2).
		Background(lipgloss.Color("#78350F")).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(WarningColor)

	// Progress bar styles
	ProgressBarStyle = lipgloss.NewStyle().
		Foreground(PrimaryColor).
		Background(SurfaceColor)

	ProgressBarFullStyle = lipgloss.NewStyle().
		Foreground(BackgroundColor).
		Background(PrimaryColor)

	// List styles
	ListItemStyle = lipgloss.NewStyle().
		Padding(0, 1)

	ListItemSelectedStyle = lipgloss.NewStyle().
		Foreground(BackgroundColor).
		Background(PrimaryColor).
		Padding(0, 1).
		Bold(true)

	// Footer styles
	FooterStyle = lipgloss.NewStyle().
		Foreground(SubtleTextColor).
		Background(SurfaceColor).
		Padding(0, 1)

	// Modal styles
	ModalStyle = lipgloss.NewStyle().
		Border(lipgloss.DoubleBorder()).
		BorderForeground(PrimaryColor).
		Background(SurfaceColor).
		Padding(2, 4)

	// Key binding styles
	KeyStyle = lipgloss.NewStyle().
		Foreground(SecondaryColor).
		Bold(true).
		Background(SurfaceColor).
		Padding(0, 1).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(MutedColor)

	KeyDescStyle = lipgloss.NewStyle().
		Foreground(TextColor).
		PaddingLeft(1)
)

// StatusColor returns the appropriate style for a user status
func StatusColor(status models.UserStatus) lipgloss.Style {
	switch status {
	case models.StatusActive:
		return StatusActiveStyle
	case models.StatusExpired:
		return StatusExpiredStyle
	case models.StatusLocked:
		return StatusLockedStyle
	case models.StatusDisabled:
		return StatusDisabledStyle
	case models.StatusPending:
		return StatusPendingStyle
	default:
		return TableCellStyle
	}
}

// TrafficColor returns color based on traffic usage percentage
func TrafficColor(usedGB, limitGB float64) lipgloss.Style {
	if limitGB <= 0 {
		return TableCellStyle
	}
	percentage := usedGB / limitGB * 100
	switch {
	case percentage >= 90:
		return DangerColor
	case percentage >= 70:
		return WarningColor
	default:
		return SuccessColor
	}
}