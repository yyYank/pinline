package browser

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/yuin/goldmark"
)

// ErrCancelled はブラウザでキャンセルされたことを表す。
var ErrCancelled = errors.New("cancelled in browser")

// submission はブラウザからの送信結果。Cancelled が true なら Composed は使わない。
type submission struct {
	Composed  string
	Cancelled bool
}

// Open は path の blockquote 化された Markdown をブロックに分け、127.0.0.1 の
// 空きポートでトークン付きのページを提供する。launch にページの URL を渡して
// ブラウザを開かせ、送信を受けたら組み立てた Markdown を path に書き込み、
// サーバーを停止して戻る。キャンセルされた場合は path を変えずに
// ErrCancelled を返す。
func Open(path string, launch func(url string) error) error {
	content, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", path, err)
	}

	token, err := newToken()
	if err != nil {
		return err
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("failed to listen: %w", err)
	}

	done := make(chan submission, 1)
	srv := &http.Server{Handler: newHandler(token, SplitBlocks(unquote(string(content))), done)}
	go srv.Serve(ln)
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(ctx)
	}()

	pageURL := fmt.Sprintf("http://%s/?t=%s", ln.Addr(), token)
	if err := launch(pageURL); err != nil {
		return fmt.Errorf("failed to open browser: %w", err)
	}

	sub := <-done
	if sub.Cancelled {
		return ErrCancelled
	}
	if err := os.WriteFile(path, []byte(sub.Composed), 0o644); err != nil {
		return fmt.Errorf("failed to write %s: %w", path, err)
	}
	return nil
}

// newHandler はページ表示（GET /）、送信（POST /submit）、コピー用の
// 組み立て（POST /compose）を扱うハンドラを返す。
// クエリの t が token と一致しないリクエストは 403 にする。送信を受けると
// 組み立てた Markdown を、キャンセル（POST /cancel）を受けるとその旨を
// done へ一度だけ送る。
func newHandler(token string, blocks []Block, done chan<- submission) http.Handler {
	var once sync.Once
	mux := http.NewServeMux()

	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		views := make([]blockView, len(blocks))
		for i, b := range blocks {
			var buf bytes.Buffer
			if err := goldmark.Convert([]byte(b.Source), &buf); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			views[i] = blockView{HTML: template.HTML(buf.String())}
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		pageTemplate.Execute(w, pageData{Token: token, Blocks: views})
	})

	mux.HandleFunc("POST /compose", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		io.WriteString(w, Compose(blocks, r.PostForm["reply"]))
	})

	mux.HandleFunc("POST /submit", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		composed := Compose(blocks, r.PostForm["reply"])
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		doneTemplate.Execute(w, nil)
		once.Do(func() { done <- submission{Composed: composed} })
	})

	mux.HandleFunc("POST /cancel", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		cancelTemplate.Execute(w, nil)
		once.Do(func() { done <- submission{Cancelled: true} })
	})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.URL.Query().Get("t")), []byte(token)) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// unquote は document.ToBlockquote の逆変換として、各行先頭の "> " または
// ">" を外す。
func unquote(s string) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		if rest, ok := strings.CutPrefix(line, "> "); ok {
			lines[i] = rest
		} else {
			lines[i] = strings.TrimPrefix(line, ">")
		}
	}
	return strings.Join(lines, "\n")
}

func newToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("failed to generate token: %w", err)
	}
	return hex.EncodeToString(b), nil
}

type blockView struct {
	HTML template.HTML
}

type pageData struct {
	Token  string
	Blocks []blockView
}

const baseStyle = `
:root { --bg: #fafafa; --fg: #1f2328; --muted: #656d76; --quote: #d0d7de; --card: #ffffff; --accent: #0969da; }
@media (prefers-color-scheme: dark) {
  :root { --bg: #0d1117; --fg: #e6edf3; --muted: #8d96a0; --quote: #30363d; --card: #161b22; --accent: #4493f8; }
}
body { margin: 0; background: var(--bg); color: var(--fg); font: 15px/1.7 -apple-system, BlinkMacSystemFont, "Hiragino Sans", sans-serif; }
main { max-width: 820px; margin: 0 auto; padding: 24px 16px 96px; }
.block { border-left: 3px solid var(--quote); padding: 0 16px; margin: 16px 0 4px; }
pre { overflow-x: auto; padding: 12px; background: var(--card); border-radius: 6px; }
textarea { box-sizing: border-box; width: 100%; min-height: 2.6em; padding: 8px; font: inherit; color: var(--fg); background: var(--card); border: 1px solid var(--quote); border-radius: 6px; resize: vertical; }
button { font: inherit; padding: 6px 18px; border: 0; border-radius: 6px; background: var(--accent); color: #fff; cursor: pointer; }
button.secondary { background: transparent; color: var(--muted); border: 1px solid var(--quote); }
.actions { position: sticky; bottom: 0; padding: 12px 0; background: var(--bg); }
`

var pageTemplate = template.Must(template.New("page").Parse(`<!doctype html>
<html lang="ja"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>pinline</title><style>` + baseStyle + `</style></head>
<body><main><form id="f" method="post" action="/submit?t={{.Token}}">
{{range .Blocks}}<div class="block">{{.HTML}}</div>
<textarea name="reply" placeholder="ここに返信"></textarea>
{{end}}<div class="actions"><button type="submit">送信</button>
<button type="button" class="secondary" id="copy">コピー</button>
<button type="submit" class="secondary" formaction="/cancel?t={{.Token}}" formnovalidate>キャンセル</button></div>
</form></main>
<script>
document.getElementById("copy").addEventListener("click", async (e) => {
  const res = await fetch("/compose?t={{.Token}}", { method: "POST", body: new URLSearchParams(new FormData(document.getElementById("f"))) });
  await navigator.clipboard.writeText(await res.text());
  e.target.textContent = "コピーしました";
  setTimeout(() => { e.target.textContent = "コピー"; }, 1500);
});
</script></body></html>`))

var doneTemplate = template.Must(template.New("done").Parse(`<!doctype html>
<html lang="ja"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>pinline</title><style>` + baseStyle + `</style></head>
<body><main><p>送信しました。このタブは閉じてかまいません。</p></main></body></html>`))

var cancelTemplate = template.Must(template.New("cancel").Parse(`<!doctype html>
<html lang="ja"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>pinline</title><style>` + baseStyle + `</style></head>
<body><main><p>キャンセルしました。このタブは閉じてかまいません。</p></main></body></html>`))
