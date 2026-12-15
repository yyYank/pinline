package cmd

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"

	"github.com/yyYank/pinline/browser"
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
	announceBrowser(os.Stderr, url)
	return exec.Command("open", url).Start()
}

// announceBrowser は開く URL と、ブラウザで送信かキャンセルをするまで
// 終了しない（その間は AI CLI 側でプロンプトを受け付けない）ことを w に表示する。
func announceBrowser(w io.Writer, url string) {
	fmt.Fprintf(w, "ブラウザで開きます: %s\n", url)
	fmt.Fprintln(w, "ブラウザで送信かキャンセルをするまで、プロンプトは受け付けません")
}
