package browser

import (
	"reflect"
	"testing"
)

func sources(blocks []Block) []string {
	out := make([]string, len(blocks))
	for i, b := range blocks {
		out[i] = b.Source
	}
	return out
}

// コードブロック内の空行ではブロックが分割されないこと
func TestSplitBlocks_FencedCodeWithBlankLine(t *testing.T) {
	src := "```go\nfunc a() {}\n\nfunc b() {}\n```\n"

	got := sources(SplitBlocks(src))

	want := []string{"```go\nfunc a() {}\n\nfunc b() {}\n```"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("SplitBlocks() = %q, want %q", got, want)
	}
}

// 見出し・段落・リストがそれぞれ別ブロックになり、原文がそのまま保たれること
func TestSplitBlocks_HeadingParagraphList(t *testing.T) {
	src := "# 見出し\n本文です。\n**強調**も含む。\n\n- a\n- b\n"

	got := sources(SplitBlocks(src))

	want := []string{"# 見出し", "本文です。\n**強調**も含む。", "- a\n- b"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("SplitBlocks() = %q, want %q", got, want)
	}
}

// 空入力ではブロックが無いこと
func TestSplitBlocks_Empty(t *testing.T) {
	if got := SplitBlocks(""); len(got) != 0 {
		t.Errorf("SplitBlocks(\"\") = %q, want empty", sources(got))
	}
}

// 返信のあるブロックだけ引用の後に返信が入り、空の返信は引用のみになり、末尾は改行で終わること
func TestCompose(t *testing.T) {
	blocks := []Block{{Source: "REST を使う。"}, {Source: "Redis を使う。\n\n"}, {Source: "以上。"}}
	replies := []string{"GraphQL とも比較して。", "  \n", ""}

	got := Compose(blocks, replies)

	want := "> REST を使う。\n\nGraphQL とも比較して。\n\n> Redis を使う。\n\n> 以上。\n"
	if got != want {
		t.Errorf("Compose() = %q, want %q", got, want)
	}
}

// 返信の数がブロックより少なくても、足りない分は空の返信として扱うこと
func TestCompose_FewerReplies(t *testing.T) {
	blocks := []Block{{Source: "a"}, {Source: "b"}}

	got := Compose(blocks, []string{"返信"})

	want := "> a\n\n返信\n\n> b\n"
	if got != want {
		t.Errorf("Compose() = %q, want %q", got, want)
	}
}
