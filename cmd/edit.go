package cmd

import (
	"fmt"
	"io"
	"os"

	"github.com/yyYank/pinline/editor"
)

// editInTempFile は content を pattern 名の一時ファイル（.md）へ保存し、
// getenv から解決したエディタで開いて、編集後の内容を返す。
// 一時ファイルは戻る前に削除する。
func editInTempFile(pattern, content string, getenv func(string) string, openEditor openEditorFunc, stderr io.Writer) (string, error) {
	tmpFile, err := os.CreateTemp("", pattern)
	if err != nil {
		return "", fmt.Errorf("failed to create temp file: %w", err)
	}
	tmpPath := tmpFile.Name()
	defer os.Remove(tmpPath)

	if _, err := tmpFile.WriteString(content); err != nil {
		tmpFile.Close()
		return "", fmt.Errorf("failed to write temp file: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return "", fmt.Errorf("failed to close temp file: %w", err)
	}

	editorCmd := editor.ResolveCommand(getenv)
	fmt.Fprintf(stderr, "Opening %s with %v...\n", tmpPath, editorCmd)

	// エディタ自体の対話的な入出力は、pinline プロセス自身の stdin/stdout は
	// AI 回答の読み込みと編集済み Markdown の返却専用に使うため使わない。
	// openEditor（本番では defaultOpenEditor）が必要に応じて /dev/tty 等へ
	// 接続してエディタを起動する。
	if err := openEditor(editorCmd, tmpPath); err != nil {
		return "", fmt.Errorf("failed to run editor: %w", err)
	}

	edited, err := os.ReadFile(tmpPath)
	if err != nil {
		return "", fmt.Errorf("failed to read edited file: %w", err)
	}
	return string(edited), nil
}
