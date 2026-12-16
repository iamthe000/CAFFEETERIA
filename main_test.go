package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func key(k tcell.Key) *tcell.EventKey { return tcell.NewEventKey(k, 0, tcell.ModNone) }
func runeKey(r rune) *tcell.EventKey  { return tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone) }

func typeRunes(e *Editor, s string) {
	for _, r := range s {
		e.handleEventKey(runeKey(r))
	}
}

func bufferText(e *Editor) string {
	out := ""
	for i, line := range e.lines {
		if i > 0 {
			out += "\n"
		}
		out += string(line)
	}
	return out
}

// 日本語入力・削除・改行で UTF-8 の途中を切らないこと。
func TestJapaneseEditing(t *testing.T) {
	e := newEditor()
	typeRunes(e, "あいうえお")
	if got := bufferText(e); got != "あいうえお" {
		t.Fatalf("入力結果 = %q", got)
	}
	if e.cursorX != 5 {
		t.Fatalf("cursorX = %d, want 5 (文字数)", e.cursorX)
	}
	e.handleEventKey(key(tcell.KeyLeft))
	e.handleEventKey(key(tcell.KeyLeft))
	e.handleEventKey(key(tcell.KeyBackspace2)) // 「う」を消す
	if got := bufferText(e); got != "あいえお" {
		t.Fatalf("Backspace 後 = %q", got)
	}
	e.handleEventKey(key(tcell.KeyDelete)) // 「え」を消す
	if got := bufferText(e); got != "あいお" {
		t.Fatalf("Delete 後 = %q", got)
	}
	e.handleEventKey(key(tcell.KeyEnter)) // 「あい|お」で改行
	if got := bufferText(e); got != "あい\nお" {
		t.Fatalf("Enter 後 = %q", got)
	}
	e.handleEventKey(key(tcell.KeyBackspace2)) // 行を結合
	if got := bufferText(e); got != "あいお" {
		t.Fatalf("行結合後 = %q", got)
	}
	if !e.dirty {
		t.Fatal("編集後は dirty になるはず")
	}
}

func TestHomeEndTab(t *testing.T) {
	e := newEditor()
	typeRunes(e, "abc")
	e.handleEventKey(key(tcell.KeyHome))
	if e.cursorX != 0 {
		t.Fatalf("Home 後 cursorX = %d", e.cursorX)
	}
	e.handleEventKey(key(tcell.KeyTab))
	e.handleEventKey(key(tcell.KeyEnd))
	if got := bufferText(e); got != "\tabc" || e.cursorX != 4 {
		t.Fatalf("Tab/End 後 = %q cursorX=%d", got, e.cursorX)
	}
	if w := displayWidth(e.lines[0]); w != 4+3 {
		t.Fatalf("displayWidth = %d, want 7", w)
	}
	if w := displayWidth([]rune("あa")); w != 3 {
		t.Fatalf("全角込み displayWidth = %d, want 3", w)
	}
}

// 本文中の ':' ではコマンドモードに入らず、行頭の ':' でのみ入る。
func TestColonOnlyAtLineStart(t *testing.T) {
	e := newEditor()
	typeRunes(e, "a:b")
	if e.commandMode {
		t.Fatal("本文中の ':' でコマンドモードに入った")
	}
	if got := bufferText(e); got != "a:b" {
		t.Fatalf("buffer = %q", got)
	}
	e.handleEventKey(key(tcell.KeyHome))
	e.handleEventKey(runeKey(':'))
	if !e.commandMode {
		t.Fatal("行頭の ':' でコマンドモードに入らなかった")
	}
}

// file_txt の後に Ctrl+S を押しても元ファイルが上書きされない。
func TestFileTxtDoesNotOverwrite(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	orig := filepath.Join(dir, "orig.txt")
	if err := os.WriteFile(orig, []byte("大事な内容"), 0644); err != nil {
		t.Fatal(err)
	}
	e := newEditor()
	e.openFile(orig)
	e.commandLine = []rune("file_txt")
	e.executeCommand()
	if e.fileName != "" {
		t.Fatalf("file_txt 後 fileName = %q, want 空", e.fileName)
	}
	e.handleEventKey(key(tcell.KeyCtrlS))
	content, err := os.ReadFile(orig)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "大事な内容" {
		t.Fatalf("元ファイルが上書きされた: %q", content)
	}
	if e.status == "" {
		t.Fatal("保存できない理由がステータスに表示されていない")
	}
}

// 未保存の変更があるとき、Ctrl+X 1回では終了しない。
func TestQuitConfirmation(t *testing.T) {
	e := newEditor()
	typeRunes(e, "x")
	e.handleEventKey(key(tcell.KeyCtrlX))
	if e.quit {
		t.Fatal("未保存のまま1回の Ctrl+X で終了した")
	}
	e.handleEventKey(key(tcell.KeyCtrlX))
	if !e.quit {
		t.Fatal("確認後の2回目の Ctrl+X で終了しなかった")
	}
}

// 保存・再読込で日本語が壊れないこと、エラーが通知されること。
func TestSaveAndOpen(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "日本語.txt")
	e := newEditor()
	typeRunes(e, "こんにちは")
	if !e.saveFile(path) || e.dirty {
		t.Fatalf("保存失敗: status=%q dirty=%v", e.status, e.dirty)
	}
	e2 := newEditor()
	e2.openFile(path)
	if got := bufferText(e2); got != "こんにちは" {
		t.Fatalf("再読込 = %q", got)
	}
	// 存在しないパスへの保存失敗はステータスで通知し、dirty を保つ。
	e2.dirty = true
	if e2.saveFile(filepath.Join(dir, "no", "such", "f.txt")) {
		t.Fatal("保存できないはずのパスで成功した")
	}
	if e2.status == "" || !e2.dirty {
		t.Fatalf("保存失敗の通知がない: status=%q dirty=%v", e2.status, e2.dirty)
	}
	// 不明なコマンドも通知される。
	e2.commandLine = []rune("bogus")
	e2.executeCommand()
	if e2.status == "" {
		t.Fatal("不明なコマンドの通知がない")
	}
}
