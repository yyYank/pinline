package browser

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// トークン付きの GET でブロックごとの HTML と返信欄が返ること
func TestHandler_GetRendersBlocks(t *testing.T) {
	blocks := []Block{{Source: "# 見出し"}, {Source: "本文"}}
	h := newHandler("tok", blocks, make(chan submission, 1))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/?t=tok", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{"<h1>見出し</h1>", "<p>本文</p>"} {
		if !strings.Contains(body, want) {
			t.Errorf("body does not contain %q", want)
		}
	}
	if got := strings.Count(body, `<textarea name="reply"`); got != 2 {
		t.Errorf("textarea count = %d, want 2", got)
	}
}

// トークンが違う・無いリクエストは 403 になること
func TestHandler_RejectsBadToken(t *testing.T) {
	h := newHandler("tok", []Block{{Source: "a"}}, make(chan submission, 1))

	cases := []struct {
		method, target string
	}{
		{http.MethodGet, "/?t=bad"},
		{http.MethodGet, "/"},
		{http.MethodPost, "/submit?t=bad"},
		{http.MethodPost, "/submit"},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(c.method, c.target, nil))
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s %s: status = %d, want 403", c.method, c.target, rec.Code)
		}
	}
}

// POST /submit で組み立て結果がファイルに書かれ、Open が戻ってサーバーが停止すること
func TestOpen_SubmitWritesFileAndStops(t *testing.T) {
	path := filepath.Join(t.TempDir(), "answer.md")
	if err := os.WriteFile(path, []byte("> REST を使う。\n>\n> Redis を使う。"), 0o644); err != nil {
		t.Fatal(err)
	}

	var pageURL string
	launch := func(u string) error {
		pageURL = u
		parsed, err := url.Parse(u)
		if err != nil {
			return err
		}
		parsed.Path = "/submit"
		resp, err := http.PostForm(parsed.String(), url.Values{"reply": {"GraphQL も", ""}})
		if err != nil {
			return err
		}
		resp.Body.Close()
		return nil
	}

	if err := Open(path, launch); err != nil {
		t.Fatalf("Open() error = %v", err)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := "> REST を使う。\n\nGraphQL も\n\n> Redis を使う。\n"
	if string(got) != want {
		t.Errorf("file = %q, want %q", got, want)
	}

	if resp, err := http.Get(pageURL); err == nil {
		resp.Body.Close()
		t.Errorf("server still responds after Open returned")
	}
}

// blockquote の "> " と ">" を外して原文に戻すこと
func TestUnquote(t *testing.T) {
	got := unquote("> a\n>\n> b\nc")

	want := "a\n\nb\nc"
	if got != want {
		t.Errorf("unquote() = %q, want %q", got, want)
	}
}

// キャンセルすると ErrCancelled が返り、ファイルは変わらないこと
func TestOpen_CancelLeavesFileUnchanged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "answer.md")
	original := "> REST を使う。"
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}

	launch := func(u string) error {
		parsed, err := url.Parse(u)
		if err != nil {
			return err
		}
		parsed.Path = "/cancel"
		resp, err := http.PostForm(parsed.String(), nil)
		if err != nil {
			return err
		}
		resp.Body.Close()
		return nil
	}

	if err := Open(path, launch); !errors.Is(err, ErrCancelled) {
		t.Fatalf("Open() error = %v, want ErrCancelled", err)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != original {
		t.Errorf("file = %q, want unchanged %q", got, original)
	}
}

// POST /compose は組み立て結果をテキストで返すだけで、送信扱いにはしないこと
func TestHandler_ComposeDoesNotSubmit(t *testing.T) {
	done := make(chan submission, 1)
	h := newHandler("tok", []Block{{Source: "REST を使う。"}}, done)

	req := httptest.NewRequest(http.MethodPost, "/compose?t=tok", strings.NewReader(url.Values{"reply": {"GraphQL も"}}.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	want := "> REST を使う。\n\nGraphQL も\n"
	if rec.Body.String() != want {
		t.Errorf("body = %q, want %q", rec.Body.String(), want)
	}
	select {
	case sub := <-done:
		t.Errorf("compose was treated as submit: %+v", sub)
	default:
	}
}
