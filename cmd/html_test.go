package cmd

import (
	"bytes"
	"net/http"
	"net/url"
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
