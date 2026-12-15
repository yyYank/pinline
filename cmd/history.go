package cmd

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"

	"github.com/yyYank/pinline/ailog"
	"github.com/yyYank/pinline/clipboard"
	"github.com/yyYank/pinline/document"
	"github.com/yyYank/pinline/editor"
	"github.com/yyYank/pinline/transport"
	"github.com/yyYank/pinline/tui"
)

var errHistoryCancelled = fmt.Errorf("history selection: %w", ErrCancelled)

type historyDeps struct {
	Provider   ailog.Provider
	Cwd        string
	N          int
	OutputFile string
	// HTML は --html 指定の有無。tmux popup で起動し直す際に引き継ぐ。
	HTML       bool
	Getenv     func(string) string
	OpenEditor openEditorFunc
	RunTUI     func(tui.SelectorModel) (tui.SelectorModel, error)
	// AfterOutput は stdout へ出力した後に呼ばれる（OutputFile 指定時は呼ばない）。
	AfterOutput afterOutputFunc

	HasTTY        func() bool
	TmuxAvailable func() bool
	SelfPath      func() (string, error)
}

func defaultHasTTY() bool {
	f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return false
	}
	f.Close()
	return true
}

func defaultRunTUI(m tui.SelectorModel) (tui.SelectorModel, error) {
	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithInputTTY())
	final, err := p.Run()
	if err != nil {
		return m, err
	}
	return final.(tui.SelectorModel), nil
}

func runHistory(deps historyDeps, stdout, stderr io.Writer) error {
	if deps.Provider == nil {
		fmt.Fprintln(stderr, "Error: セッションログが見つかりません。")
		return fmt.Errorf("no AI log provider detected")
	}

	logPath, err := deps.Provider.CurrentLogPath()
	if err != nil {
		fmt.Fprintln(stderr, "Error: セッションログが見つかりません。")
		return err
	}

	entries, err := deps.Provider.ReadAssistantTexts(logPath, deps.N)
	if err != nil {
		fmt.Fprintln(stderr, "Error: assistant応答が見つかりません。")
		return err
	}

	hasTTY := deps.HasTTY
	if hasTTY == nil {
		hasTTY = defaultHasTTY
	}
	if !hasTTY() && deps.OutputFile == "" {
		if deps.inTmux() {
			return deps.runViaTmuxPopup(stdout, stderr)
		}
		return fmt.Errorf("TUI error: TTYが無く、tmuxも利用できません。tmux内で実行してください")
	}

	m := tui.NewSelectorModel(entries)
	result, err := deps.RunTUI(m)
	if err != nil {
		return fmt.Errorf("TUI error: %w", err)
	}

	if result.Cancelled() || result.Selected() == nil {
		return errHistoryCancelled
	}

	selected := result.Selected()
	quoted := document.ToBlockquote(selected.Text)

	edited, err := editInTempFile("pinline-history-*.md", quoted, deps.Getenv, deps.OpenEditor, stderr)
	if err != nil {
		return err
	}

	if deps.OutputFile != "" {
		return os.WriteFile(deps.OutputFile, []byte(edited), 0o644)
	}

	return deps.writeStdout(stdout, stderr, edited)
}

// writeStdout は text を stdout へ出力し、AfterOutput があれば続けて呼ぶ。
func (d historyDeps) writeStdout(stdout, stderr io.Writer, text string) error {
	if err := transport.WriteStdout(stdout, text); err != nil {
		return err
	}
	if d.AfterOutput != nil {
		d.AfterOutput(text, stderr)
	}
	return nil
}

func (d historyDeps) inTmux() bool {
	getenv := d.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	tmuxAvail := d.TmuxAvailable
	if tmuxAvail == nil {
		tmuxAvail = editor.DefaultTmuxAvailable
	}
	return getenv("TMUX") != "" && tmuxAvail()
}

func (d historyDeps) runViaTmuxPopup(stdout, stderr io.Writer) error {
	selfPath := d.SelfPath
	if selfPath == nil {
		selfPath = os.Executable
	}
	exe, err := selfPath()
	if err != nil {
		return fmt.Errorf("failed to resolve self path: %w", err)
	}

	outputFile, err := os.CreateTemp("", "pinline-history-output-*.md")
	if err != nil {
		return fmt.Errorf("failed to create output file: %w", err)
	}
	outputPath := outputFile.Name()
	outputFile.Close()
	defer os.Remove(outputPath)

	fmt.Fprintln(stderr, "tmux popupで履歴選択UIを起動します。")

	args := []string{
		"display-popup", "-E", "-w", "90%", "-h", "90%", "-d", d.Cwd, "--",
		exe, "history", "-n", strconv.Itoa(d.N), "--_output", outputPath,
	}
	if d.HTML {
		args = append(args, "--html")
	}
	cmd := exec.Command("tmux", args...)
	cmd.Stdin = nil
	if f, ok := stderr.(*os.File); ok {
		cmd.Stdout = f
		cmd.Stderr = f
	}
	runErr := cmd.Run()

	result, err := os.ReadFile(outputPath)
	if err != nil {
		if runErr != nil {
			return fmt.Errorf("tmux popup failed: %w", runErr)
		}
		return fmt.Errorf("failed to read popup output: %w", err)
	}
	if len(result) == 0 {
		return errHistoryCancelled
	}

	return d.writeStdout(stdout, stderr, string(result))
}

func newHistoryCmd() *cobra.Command {
	var n int
	var outputFile string
	var htmlFlag bool

	cmd := &cobra.Command{
		Use:   "history",
		Short: "過去のAI応答履歴を選択してエディタで開く",
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd, _ := os.Getwd()
			provider := ailog.Detect(os.Getenv, cwd)

			deps := historyDeps{
				Provider:      provider,
				Cwd:           cwd,
				N:             n,
				OutputFile:    outputFile,
				Getenv:        os.Getenv,
				OpenEditor:    defaultOpenEditor,
				RunTUI:        defaultRunTUI,
				HasTTY:        defaultHasTTY,
				TmuxAvailable: editor.DefaultTmuxAvailable,
			}
			if htmlFlag {
				deps.HTML = true
				deps.OpenEditor = browserOpenEditor(defaultLaunchBrowser)
				deps.AfterOutput = copyToClipboard(clipboard.WriteClipboard)
			}

			return runHistory(deps, cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}

	cmd.Flags().IntVarP(&n, "number", "n", 10, "表示する履歴の件数")
	cmd.Flags().BoolVar(&htmlFlag, "html", false, "エディタの代わりにブラウザでインライン返信を書く")
	cmd.Flags().StringVar(&outputFile, "_output", "", "")
	cmd.Flags().MarkHidden("_output")

	return cmd
}
