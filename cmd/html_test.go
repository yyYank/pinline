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

	want := "> REST を使う。\n\nGraphQL も\n"
	if stdout.String() != want {
		t.Errorf("stdout = %q, want %q", stdout.String(), want)
	}
}

// history --html のときは選んだ履歴をブラウザで編集し、stdout に出すこと
func TestRunHistory_HTML(t *testing.T) {
	provider, cwd := setupTestLog(t)

	deps := historyDeps{
		Provider:   provider,
		Cwd:        cwd,
		N:          10,
		HasTTY:     alwaysHasTTY,
		Getenv:     func(string) string { return "" },
		OpenEditor: browserOpenEditor(replyLauncher("返信")),
		RunTUI:     fakeRunTUI(0),
	}

	var stdout, stderr bytes.Buffer
	if err := runHistory(deps, &stdout, &stderr); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := "> 三番目の回答\n\n返信\n"
	if stdout.String() != want {
		t.Errorf("stdout = %q, want %q", stdout.String(), want)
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

// --html のときは $EDITOR を開く旨の「Opening ... with [vi]」を表示しないこと
func TestRun_HTML_DoesNotAnnounceEditor(t *testing.T) {
	src := inputSource{AILog: fakeAILog{text: "REST を使う。"}}
	var stdout, stderr bytes.Buffer

	err := run(src, &stdout, &stderr, func(string) string { return "" }, browserOpenEditor(replyLauncher("")), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if strings.Contains(stderr.String(), "Opening") {
		t.Errorf("stderr = %q, want no editor announcement", stderr.String())
	}
}

// ブラウザを開くときに、URL と「送信かキャンセルまでプロンプトを受け付けない」旨を表示すること
func TestAnnounceBrowser(t *testing.T) {
	var stderr bytes.Buffer

	announceBrowser(&stderr, "http://127.0.0.1:1234/?t=tok")

	for _, want := range []string{"http://127.0.0.1:1234/?t=tok", "ブラウザで送信かキャンセルをするまで、プロンプトは受け付けません"} {
		if !strings.Contains(stderr.String(), want) {
			t.Errorf("stderr = %q, want to contain %q", stderr.String(), want)
		}
	}
}
