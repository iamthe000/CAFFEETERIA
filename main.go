package main

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/mattn/go-runewidth"
)

const (
	EditorName = "CAFFEETERIA"
	Version    = "1.0.0"

	tabWidth = 4
)

// Editor はバッファを []rune の行の集まりとして保持する。
// カーソル位置 (cursorX) もバイト数ではなく文字数なので、
// 日本語などのマルチバイト文字の途中でスライスを切ることがない。
type Editor struct {
	screen      tcell.Screen
	lines       [][]rune
	cursorX     int // 行内の文字数 (rune 単位)
	cursorY     int
	goalX       int // 上下移動時に保ちたい列 (rune 単位)
	offsetX     int // 横スクロール量 (rune 単位)
	offsetY     int // 縦スクロール量 (行単位)
	fileName    string
	dirty       bool // 未保存の変更があるか
	status      string
	confirmQuit bool // 未保存のまま終了しようとして確認待ちか
	quit        bool
	commandMode bool
	commandLine []rune
}

func newEditor() *Editor {
	return &Editor{lines: [][]rune{{}}}
}

func main() {
	e := newEditor()

	// コマンドライン引数でファイルを開ける: ./caffeeteria [file]
	if len(os.Args) > 1 {
		e.openFile(os.Args[1])
	}

	s, err := tcell.NewScreen()
	if err != nil {
		log.Fatalf("%v", err)
	}
	if err := s.Init(); err != nil {
		log.Fatalf("%v", err)
	}
	defer s.Fini()

	defStyle := tcell.StyleDefault.Background(tcell.ColorReset).Foreground(tcell.ColorReset)
	s.SetStyle(defStyle)
	e.screen = s

	for !e.quit {
		e.draw()
		ev := s.PollEvent()
		switch ev := ev.(type) {
		case *tcell.EventKey:
			e.handleEventKey(ev)
		case *tcell.EventResize:
			s.Sync()
		}
	}
}

func (e *Editor) handleEventKey(ev *tcell.EventKey) {
	if e.commandMode {
		e.handleCommandKey(ev)
		return
	}
	switch ev.Key() {
	case tcell.KeyCtrlX:
		e.requestQuit(false)
		return
	case tcell.KeyCtrlS:
		e.confirmQuit = false
		e.saveFile(e.fileName)
		return
	case tcell.KeyCtrlO:
		e.confirmQuit = false
		e.commandMode = true
		e.commandLine = []rune("open ")
		return
	}
	// ':' は行頭でのみコマンドモードに入る。本文中で ':' を
	// 打っても通常の文字として入力される。
	if ev.Key() == tcell.KeyRune && ev.Rune() == ':' && e.cursorX == 0 {
		e.confirmQuit = false
		e.commandMode = true
		e.commandLine = nil
		return
	}
	e.confirmQuit = false
	e.handleKey(ev)
}

// requestQuit は未保存の変更があれば一度だけ確認を挟む。
func (e *Editor) requestQuit(force bool) {
	if e.dirty && !force && !e.confirmQuit {
		e.confirmQuit = true
		e.status = "未保存の変更があります。もう一度 Ctrl+X (または :q!) で終了、Ctrl+S で保存"
		return
	}
	e.quit = true
}

func (e *Editor) draw() {
	e.screen.Clear()
	w, h := e.screen.Size()
	if w <= 0 || h < 3 {
		e.screen.Show()
		return
	}
	viewH := h - 2 // ヘッダーとステータス行を除いた本文の高さ

	e.clampCursor()
	e.scrollToCursor(w, viewH)

	headerStyle := tcell.StyleDefault.Foreground(tcell.ColorBlack).Background(tcell.ColorWhite)
	fname := e.fileName
	if fname == "" {
		fname = "[New File]"
	}
	dirtyMark := ""
	if e.dirty {
		dirtyMark = " [+]"
	}
	headerText := fmt.Sprintf(" %s v%s | File: %s%s | 行頭: :cmd, Ctrl+S: Save, Ctrl+X: Exit",
		EditorName, Version, fname, dirtyMark)
	for i := 0; i < w; i++ {
		e.screen.SetContent(i, 0, ' ', nil, headerStyle)
	}
	e.puts(0, 0, w, 0, headerStyle, []rune(headerText))

	for row := 0; row < viewH; row++ {
		y := e.offsetY + row
		if y >= len(e.lines) {
			break
		}
		line := e.lines[y]
		if e.offsetX < len(line) {
			e.puts(0, row+1, w, displayWidth(line[:e.offsetX]), tcell.StyleDefault, line[e.offsetX:])
		}
	}

	footerStyle := tcell.StyleDefault.Background(tcell.ColorDarkBlue).Foreground(tcell.ColorWhite)
	for i := 0; i < w; i++ {
		e.screen.SetContent(i, h-1, ' ', nil, footerStyle)
	}
	if e.commandMode {
		e.puts(0, h-1, w, 0, footerStyle, append([]rune{':'}, e.commandLine...))
		e.screen.ShowCursor(min(displayWidth(e.commandLine)+1, w-1), h-1)
	} else {
		status := e.status
		if status == "" {
			status = fmt.Sprintf(" %d行 %d列", e.cursorY+1, e.cursorX+1)
		} else {
			status = " " + status
		}
		e.puts(0, h-1, w, 0, footerStyle, []rune(status))
		e.screen.ShowCursor(e.cursorDisplayX(w), e.cursorY-e.offsetY+1)
	}

	e.screen.Show()
}

func (e *Editor) clampCursor() {
	if len(e.lines) == 0 {
		e.lines = [][]rune{{}}
	}
	e.cursorY = max(0, min(e.cursorY, len(e.lines)-1))
	e.cursorX = max(0, min(e.cursorX, len(e.lines[e.cursorY])))
}

// scrollToCursor はカーソルが見える位置まで表示範囲をずらす。
func (e *Editor) scrollToCursor(w, viewH int) {
	if e.cursorY < e.offsetY {
		e.offsetY = e.cursorY
	}
	if e.cursorY >= e.offsetY+viewH {
		e.offsetY = e.cursorY - viewH + 1
	}
	e.offsetY = max(0, e.offsetY)

	if e.cursorX < e.offsetX {
		e.offsetX = e.cursorX
	}
	// カーソルの表示列が画面幅に収まるまで右へずらす。
	for e.offsetX < e.cursorX && e.cursorDisplayX(w) >= w {
		e.offsetX++
	}
}

// cursorDisplayX は全角文字とタブを考慮したカーソルの表示列。
func (e *Editor) cursorDisplayX(w int) int {
	line := e.lines[e.cursorY]
	from := min(e.offsetX, len(line))
	to := min(e.cursorX, len(line))
	if to < from {
		to = from
	}
	// タブ幅は行頭からの列で決まるため、表示開始位置までの幅も数える。
	return displayWidth(line[:to]) - displayWidth(line[:from])
}

// displayWidth は全角=2、タブ=次の tabWidth の倍数までの幅として数える。
func displayWidth(runes []rune) int {
	col := 0
	for _, r := range runes {
		col += runeDisplayWidth(r, col)
	}
	return col
}

func runeDisplayWidth(r rune, col int) int {
	if r == '\t' {
		return tabWidth - col%tabWidth
	}
	if sw := runewidth.RuneWidth(r); sw > 0 {
		return sw
	}
	return 1
}

// puts は runes を描画する。画面幅を超える分と、右端で全角が
// はみ出す分は描かない。
func (e *Editor) puts(x, y, maxX, startCol int, style tcell.Style, runes []rune) {
	col := startCol // タブ幅計算用の論理列 (横スクロール分を含む)
	for _, r := range runes {
		sw := runeDisplayWidth(r, col)
		col += sw
		if x+sw > maxX {
			break
		}
		if r == '\t' {
			x += sw
			continue
		}
		e.screen.SetContent(x, y, r, nil, style)
		x += sw
	}
}

func (e *Editor) markDirty() {
	e.dirty = true
	e.status = ""
	e.goalX = e.cursorX
}

func (e *Editor) handleKey(ev *tcell.EventKey) {
	line := e.lines[e.cursorY]
	switch ev.Key() {
	case tcell.KeyEnter:
		after := append([]rune{}, line[e.cursorX:]...)
		e.lines[e.cursorY] = line[:e.cursorX]
		e.lines = append(e.lines, nil)
		copy(e.lines[e.cursorY+2:], e.lines[e.cursorY+1:])
		e.lines[e.cursorY+1] = after
		e.cursorY++
		e.cursorX = 0
		e.markDirty()
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if e.cursorX > 0 {
			e.lines[e.cursorY] = append(line[:e.cursorX-1], line[e.cursorX:]...)
			e.cursorX--
			e.markDirty()
		} else if e.cursorY > 0 {
			prevLen := len(e.lines[e.cursorY-1])
			e.lines[e.cursorY-1] = append(e.lines[e.cursorY-1], line...)
			e.lines = append(e.lines[:e.cursorY], e.lines[e.cursorY+1:]...)
			e.cursorY--
			e.cursorX = prevLen
			e.markDirty()
		}
	case tcell.KeyDelete:
		if e.cursorX < len(line) {
			e.lines[e.cursorY] = append(line[:e.cursorX], line[e.cursorX+1:]...)
			e.markDirty()
		} else if e.cursorY < len(e.lines)-1 {
			e.lines[e.cursorY] = append(line, e.lines[e.cursorY+1]...)
			e.lines = append(e.lines[:e.cursorY+1], e.lines[e.cursorY+2:]...)
			e.markDirty()
		}
	case tcell.KeyTab:
		e.insertRune('\t')
	case tcell.KeyHome:
		e.cursorX = 0
		e.goalX = 0
	case tcell.KeyEnd:
		e.cursorX = len(line)
		e.goalX = e.cursorX
	case tcell.KeyUp:
		e.moveVertical(-1)
	case tcell.KeyDown:
		e.moveVertical(1)
	case tcell.KeyPgUp:
		e.moveVertical(-10)
	case tcell.KeyPgDn:
		e.moveVertical(10)
	case tcell.KeyLeft:
		if e.cursorX > 0 {
			e.cursorX--
		} else if e.cursorY > 0 {
			e.cursorY--
			e.cursorX = len(e.lines[e.cursorY])
		}
		e.goalX = e.cursorX
	case tcell.KeyRight:
		if e.cursorX < len(line) {
			e.cursorX++
		} else if e.cursorY < len(e.lines)-1 {
			e.cursorY++
			e.cursorX = 0
		}
		e.goalX = e.cursorX
	case tcell.KeyRune:
		e.insertRune(ev.Rune())
	}
}

func (e *Editor) insertRune(r rune) {
	line := e.lines[e.cursorY]
	line = append(line, 0)
	copy(line[e.cursorX+1:], line[e.cursorX:])
	line[e.cursorX] = r
	e.lines[e.cursorY] = line
	e.cursorX++
	e.markDirty()
}

func (e *Editor) moveVertical(delta int) {
	e.cursorY = max(0, min(e.cursorY+delta, len(e.lines)-1))
	e.cursorX = min(e.goalX, len(e.lines[e.cursorY]))
}

func (e *Editor) handleCommandKey(ev *tcell.EventKey) {
	switch ev.Key() {
	case tcell.KeyEnter:
		e.commandMode = false
		e.executeCommand()
	case tcell.KeyEsc:
		e.commandMode = false
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if len(e.commandLine) > 0 {
			e.commandLine = e.commandLine[:len(e.commandLine)-1]
		} else {
			e.commandMode = false
		}
	case tcell.KeyRune:
		e.commandLine = append(e.commandLine, ev.Rune())
	}
}

func (e *Editor) executeCommand() {
	parts := strings.Fields(string(e.commandLine))
	if len(parts) == 0 {
		return
	}
	cmd := parts[0]
	args := parts[1:]
	// open! / new! / file_txt! / q! のように末尾の ! で
	// 未保存の変更を破棄してよいことを示す。
	force := strings.HasSuffix(cmd, "!")
	cmd = strings.TrimSuffix(cmd, "!")

	// バッファを置き換えるコマンドは、未保存の変更を黙って捨てない。
	discardGuard := func() bool {
		if e.dirty && !force {
			e.status = "未保存の変更があります。保存するか、コマンド末尾に ! を付けて破棄してください"
			return false
		}
		return true
	}

	switch cmd {
	case "open":
		if len(args) == 0 {
			e.status = "使い方: open <filename>"
			return
		}
		if discardGuard() {
			e.openFile(args[0])
		}
	case "new":
		if len(args) == 0 {
			e.status = "使い方: new <filename>"
			return
		}
		if discardGuard() {
			e.resetBuffer([][]rune{{}}, args[0])
			e.status = "新規ファイル: " + args[0]
		}
	case "save", "w":
		target := e.fileName
		if len(args) > 0 {
			target = args[0]
		}
		e.saveFile(target)
	case "file_txt":
		if discardGuard() {
			e.generateTree()
		}
	case "q", "quit", "exit":
		e.requestQuit(force)
	case "wq":
		target := e.fileName
		if len(args) > 0 {
			target = args[0]
		}
		if e.saveFile(target) {
			e.quit = true
		}
	default:
		e.status = "不明なコマンド: " + cmd
	}
}

func (e *Editor) resetBuffer(lines [][]rune, fileName string) {
	if len(lines) == 0 {
		lines = [][]rune{{}}
	}
	e.lines = lines
	e.fileName = fileName
	e.cursorX, e.cursorY, e.goalX = 0, 0, 0
	e.offsetX, e.offsetY = 0, 0
	e.dirty = false
	e.confirmQuit = false
}

func (e *Editor) openFile(name string) {
	content, err := os.ReadFile(name)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			// 存在しないファイルは新規バッファとして開く (保存で作成)。
			e.resetBuffer([][]rune{{}}, name)
			e.status = "新規ファイル: " + name
			return
		}
		e.status = fmt.Sprintf("開けませんでした: %s (%v)", name, err)
		return
	}
	text := strings.ReplaceAll(string(content), "\r\n", "\n")
	parts := strings.Split(text, "\n")
	lines := make([][]rune, len(parts))
	for i, p := range parts {
		lines[i] = []rune(strings.TrimSuffix(p, "\r"))
	}
	e.resetBuffer(lines, name)
	e.status = "開きました: " + name
}

// saveFile は保存できたら true を返す。保存先が無い・失敗した場合は
// ステータス行に理由を表示し、バッファや fileName は変えない。
func (e *Editor) saveFile(name string) bool {
	if name == "" {
		e.status = "保存先がありません。:save <filename> で名前を付けて保存してください"
		return false
	}
	parts := make([]string, len(e.lines))
	for i, line := range e.lines {
		parts[i] = string(line)
	}
	if err := os.WriteFile(name, []byte(strings.Join(parts, "\n")), 0644); err != nil {
		e.status = fmt.Sprintf("保存できませんでした: %s (%v)", name, err)
		return false
	}
	e.fileName = name
	e.dirty = false
	e.status = "保存しました: " + name
	return true
}

func (e *Editor) generateTree() {
	tree := [][]rune{[]rune("--- Project Tree ---")}
	err := filepath.Walk(".", func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil // 読めない場所は飛ばして続行する
		}
		if info.IsDir() && info.Name() == ".git" && path != "." {
			return filepath.SkipDir
		}
		depth := strings.Count(path, string(os.PathSeparator))
		indent := strings.Repeat("  ", depth)
		icon := "📄 "
		if info.IsDir() {
			icon = "📁 "
		}
		tree = append(tree, []rune(indent+icon+filepath.Base(path)))
		return nil
	})
	if err != nil {
		e.status = fmt.Sprintf("ツリーを生成できませんでした (%v)", err)
		return
	}
	// ツリー表示はどのファイルにも紐付かない。fileName をリセットして、
	// この後の Ctrl+S で元のファイルがツリー文字列で
	// 上書きされる事故を防ぐ (明示的な :save <filename> は可能)。
	e.resetBuffer(tree, "")
	e.status = "プロジェクトツリー (保存先なし。Ctrl+S では上書きされません)"
}
