package cmd

import (
	"bytes"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// replyLauncher はブラウザの代わりに、各ブロックへ replies を返信として送信する launch 関数を作る。
func replyLauncher(replies ...string) func(string) error {
	return func(u string) error {
		parsed, err := url.Parse(u)
		if err != nil {
			return err
		}
		parsed.Path = "/submit"
		resp, err := http.PostForm(parsed.String(), url.Values{"reply": replies})
		if err != nil {
			return err
		}
		resp.Body.Close()
		return nil
	}
}

// --html のときはエディタの代わりにブラウザ版が呼ばれ、組み立て結果が stdout に出ること
func TestRun_HTML_WritesComposedToStdout(t *testing.T) {
	if NewRootCmd().Flags().Lookup("html") == nil {
		t.Error("--html flag is not registered")
	}

	src := inputSource{AILog: fakeAILog{text: "REST を使う。"}}
	var stdout, stderr bytes.Buffer

	err := run(src, &stdout, &stderr, func(string) string { return "" }, browserOpenEditor(replyLauncher("GraphQL も")), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := "> REST を使う。\n\nGraphQL も"
	if stdout.String() != want {
		t.Errorf("stdout = %q, want %q", stdout.String(), want)
	}
}

// --html のときは組み立て結果がクリップボードにもコピーされること
func TestRun_HTML_CopiesToClipboard(t *testing.T) {
	src := inputSource{AILog: fakeAILog{text: "REST を使う。"}}
	var stdout, stderr bytes.Buffer

	var copied string
	write := func(_ []string, text string) error {
		copied = text
		return nil
	}

	err := run(src, &stdout, &stderr, func(string) string { return "" }, browserOpenEditor(replyLauncher("GraphQL も")), copyToClipboard(write))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := "> REST を使う。\n\nGraphQL も"
	if copied != want {
		t.Errorf("copied = %q, want %q", copied, want)
	}
}

// history --html のときは選んだ履歴をブラウザで編集し、stdout に出してクリップボードにもコピーすること
func TestRunHistory_HTML(t *testing.T) {
	provider, cwd := setupTestLog(t)

	var copied string
	write := func(_ []string, text string) error {
		copied = text
		return nil
	}

	deps := historyDeps{
		Provider:    provider,
		Cwd:         cwd,
		N:           10,
		HasTTY:      alwaysHasTTY,
		Getenv:      func(string) string { return "" },
		OpenEditor:  browserOpenEditor(replyLauncher("返信")),
		RunTUI:      fakeRunTUI(0),
		AfterOutput: copyToClipboard(write),
	}

	var stdout, stderr bytes.Buffer
	if err := runHistory(deps, &stdout, &stderr); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := "> 三番目の回答\n\n返信"
	if stdout.String() != want {
		t.Errorf("stdout = %q, want %q", stdout.String(), want)
	}
	if copied != want {
		t.Errorf("copied = %q, want %q", copied, want)
	}
}

// tmux popup で起動し直すとき、引数に --html を引き継ぐこと
func TestRunHistory_HTML_TmuxPopupPassesFlag(t *testing.T) {
	provider, cwd := setupTestLog(t)

	binDir := t.TempDir()
	argsFile := filepath.Join(binDir, "args")
	script := "#!/bin/sh\necho \"$@\" > " + argsFile + "\n"
	if err := os.WriteFile(filepath.Join(binDir, "tmux"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	deps := historyDeps{
		Provider: provider,
		Cwd:      cwd,
		N:        10,
		HTML:     true,
		HasTTY:   func() bool { return false },
		Getenv: func(key string) string {
			if key == "TMUX" {
				return "1"
			}
			return ""
		},
		TmuxAvailable: func() bool { return true },
		SelfPath:      func() (string, error) { return "/path/to/pinline", nil },
	}

	var stdout, stderr bytes.Buffer
	runHistory(deps, &stdout, &stderr)

	got, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatalf("tmux was not invoked: %v", err)
	}
	if !strings.Contains(string(got), "--html") {
		t.Errorf("tmux args = %q, want to contain --html", got)
	}
}
