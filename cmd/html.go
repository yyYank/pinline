package cmd

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"

	"github.com/yyYank/pinline/browser"
	"github.com/yyYank/pinline/clipboard"
)

// browserOpenEditor は $EDITOR の代わりに、launch で開いたブラウザ上で
// path を編集させる openEditorFunc を返す。ブラウザでのキャンセルは
// ErrCancelled（exit 0）として扱う。
func browserOpenEditor(launch func(url string) error) openEditorFunc {
	return func(_ []string, path string) error {
		err := browser.Open(path, launch)
		if errors.Is(err, browser.ErrCancelled) {
			return ErrCancelled
		}
		return err
	}
}

// defaultLaunchBrowser は URL を stderr に表示し、macOS の open で
// 既定のブラウザを開く。
func defaultLaunchBrowser(url string) error {
	fmt.Fprintf(os.Stderr, "ブラウザで開きます: %s\n", url)
	return exec.Command("open", url).Start()
}

// copyToClipboard は stdout 出力後に結果を write でクリップボードへ
// コピーする afterOutputFunc を返す。失敗しても警告のみで処理は続ける。
func copyToClipboard(write func([]string, string) error) afterOutputFunc {
	return func(text string, stderr io.Writer) {
		if err := write(clipboard.DefaultWriteCommand, text); err != nil {
			fmt.Fprintf(stderr, "Warning: クリップボードへのコピーに失敗しました: %v\n", err)
			return
		}
		fmt.Fprintln(stderr, "プロンプトをクリップボードにコピーしました")
	}
}
