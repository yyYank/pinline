// Package browser はブラウザ上でインライン返信を書くための処理を提供する。
package browser

import (
	"bytes"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/text"

	"github.com/yyYank/pinline/document"
)

// Block は AI 回答をトップレベルの Markdown ブロック単位に分けたもの。
type Block struct {
	// Source はブロックの原文（末尾の空行は含まない）。
	Source string
}

// SplitBlocks は src を goldmark でパースし、トップレベルノードの開始位置で
// 原文を区切ってブロックの列を返す。コードブロック内の空行では分割しない。
func SplitBlocks(src string) []Block {
	source := []byte(src)
	doc := goldmark.New().Parser().Parse(text.NewReader(source))

	var starts []int
	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		pos := n.Pos()
		if pos < 0 {
			continue
		}
		// インデント分を含めるため行頭まで戻す
		starts = append(starts, bytes.LastIndexByte(source[:pos], '\n')+1)
	}

	blocks := make([]Block, 0, len(starts))
	for i, start := range starts {
		end := len(source)
		if i+1 < len(starts) {
			end = starts[i+1]
		}
		s := strings.TrimRight(string(source[start:end]), " \t\n")
		if s == "" {
			continue
		}
		blocks = append(blocks, Block{Source: s})
	}
	return blocks
}

// Compose はブロックと返信を、引用の直後に返信を置くインライン返信形式の
// Markdown へ組み立てる。空白だけの返信や足りない返信は引用のみにする。
// 結果はエディタで保存したファイルと同じく改行で終わる。
func Compose(blocks []Block, replies []string) string {
	parts := make([]string, 0, len(blocks)*2)
	for i, b := range blocks {
		parts = append(parts, document.ToBlockquote(strings.TrimRight(b.Source, "\n")))
		if i < len(replies) {
			if reply := strings.TrimSpace(replies[i]); reply != "" {
				parts = append(parts, reply)
			}
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, "\n\n") + "\n"
}
