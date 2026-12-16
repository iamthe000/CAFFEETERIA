# CAFFEETERIA

**CAFFEE_Editorの軽量版です**
<a href="https://github.com/iamthe000/CAFFEE_Editor">CAFFEE_Editor</a>

[![License](https://img.shields.io/badge/license-GNU-blue.svg)](LICENSE)

**CAFFEETERIA** is a ultra-lightweight, TUI-based text editor written in Go. Designed for developers who need a simple, fast, and no-frills editing environment within their terminal.

## 🚀 Features

- **Minimalist TUI**: A distraction-free interface that stays out of your way.
- **Efficient Command System**: Access file operations and utilities via a familiar colon-prefixed command line.
- **Project Exploration**: Built-in directory tree generator to visualize your project structure.
- **Standard Keybindings**: Supports common terminal editor shortcuts for a smooth transition.
- **Cross-Platform**: Leverage Go's portability to run CAFFEETERIA on Linux, macOS, and Windows.

## 🛠 Installation

### Prerequisites

- [Go](https://golang.org/dl/) (version 1.24.4 or later)

### Build from Source

Clone the repository and build the executable:

```bash
git clone https://github.com/iamthe000/caffeeteria.git
cd caffeeteria
go build -o caffeeteria main.go
```

Move the binary to your path (optional):

```bash
mv caffeeteria /usr/local/bin/
```

## ⌨️ Usage

Launch the editor by running:

```bash
./caffeeteria [filename]
```

With a filename argument the file is opened directly (a non-existent
path starts a new buffer that is created on save).

### Keybindings

| Key | Action |
|-----|--------|
| `Ctrl + S` | Save the current file |
| `Ctrl + O` | Prompt to open a file |
| `Ctrl + X` | Exit CAFFEETERIA |
| `:` (at line start) | Enter Command Mode (`:` in text is typed normally) |
| `Arrows` | Navigate the cursor |
| `Home` / `End` | Start / end of line |
| `PageUp` / `PageDown` | Move 10 lines |
| `Tab` | Insert a tab |
| `Backspace` | Delete character / Join lines |
| `Delete` | Delete next character / Join lines |
| `Enter` | New line |

### Command Reference

Press `:` at the start of a line to enter command mode, then type one of the following:

- `open <filename>`: Load a file into the buffer.
- `new <filename>`: Create a new file buffer.
- `save [filename]` / `w [filename]`: Save the current buffer. If a filename is provided, it saves as that file.
- `file_txt`: Generate a visual tree of the current directory. The tree is not tied to any file, so `Ctrl+S` afterwards will not overwrite the previously opened file.
- `q` / `wq`: Quit / save and quit. With unsaved changes, quitting (including `Ctrl+X`) asks for confirmation; append `!` (e.g. `q!`, `open! <filename>`) to discard unsaved changes.
- `Esc`: Exit command mode.

Japanese and other multibyte text is edited per character, and long
files/lines scroll to follow the cursor. Errors are shown in the
status line at the bottom.

## 📁 Project Structure

CAFFEETERIA is designed with simplicity in mind:

- `main.go`: The core logic of the editor, handling TUI rendering and event loops.
- `go.mod` / `go.sum`: Dependency management.

## 📄 License

This project is licensed under the GNU License - see the [LICENSE](LICENSE) file for details.

---

*Made with ☕ and Go.*
