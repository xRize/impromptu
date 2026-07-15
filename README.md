# impromptu

```
.__                                            __
|__| _____ _____________  ____   _____ _______/  |_ __ __
|  |/     \____ \_  __ \/  _ \ /     \____ \   __\  |  \
|  |  Y Y  \  |_> >  | \(  <_> )  Y Y  \  |_> >  | |  |  /
|__|__|_|  /   __/|__|   \____/|__|_|  /   __/|__| |____/
         \/|__|                      \/|__|
```

A Go + Bubble Tea TUI prompt optimizer. Open the app, start typing a prompt, and
let a local Ollama model improve it using a live index of the files in the
current directory.

While you type, `impromptu` scans the directory, ranks the important files, and
asks the AI to take notes on what the project does. When you submit your prompt,
the AI uses those notes to rewrite your prompt into a detailed, production-ready
prompt with clear sections: role, project context, objective, implementation
requirements, deliverables, constraints, and success criteria.

## Requirements

- Go 1.26.4 or newer
- [Ollama](https://ollama.com/) running at `http://localhost:11434`, or a
  reachable Ollama-compatible host configured with `OLLAMA_HOST`
- The model selected by `IMPROMPTU_MODEL` or `-model` available to Ollama

## Installation

Clone the repository first:

```bash
git clone https://github.com/xRize/impromptu.git
cd impromptu
```

### Option 1: build and install system-wide

```bash
make build
sudo make install
```

This installs `impromptu` to `/usr/local/bin`.

### Option 2: user install to `$GOPATH/bin`

```bash
make build
make install-user
```

Make sure `$GOPATH/bin` is on your `PATH`.

### Option 3: `go install`

```bash
go install github.com/xRize/impromptu@main
```

Make sure the Go install directory is on your `PATH`.

## Usage

Run from any project folder:

```bash
cd /path/to/your/project
impromptu
```

The scanner walks the directory recursively, respects `.gitignore` files, and
skips built-in binary, generated, and oversized-file patterns. The optimized
prompt is saved as `optimized.md` in the current working directory when you
press `s`.

Use flags to override defaults:

```bash
impromptu -dir /path/to/project -model kimi-k2.6:cloud -host http://localhost:11434
```

## CLI flags

| Flag        | Default                         | Description                          |
|-------------|---------------------------------|--------------------------------------|
| `-dir`      | current working directory       | Directory to scan                    |
| `-model`    | value of `IMPROMPTU_MODEL`      | Ollama model tag                     |
| `-host`     | value of `OLLAMA_HOST`          | Ollama server URL                    |
| `-version`  | false                           | Print version and exit               |

## Environment variables

| Variable          | Default                  | Description                |
|-------------------|--------------------------|----------------------------|
| `OLLAMA_HOST`     | `http://localhost:11434` | Ollama server URL          |
| `IMPROMPTU_MODEL` | `kimi-k2.6:cloud`        | Model tag passed to Ollama |

## TUI controls

- **Input screen**
  - `ctrl+enter` or `f5` — optimize the prompt
  - `q` — quit (only when the textarea is empty)
  - On wide terminals (≥ 100 columns), an indexed-files panel appears on the right

- **Result screen**
  - `s` — save the optimized prompt to `optimized.md`
  - `c` — copy to the system clipboard via `xclip` or `wl-copy`
  - `e` — edit/re-optimize the original prompt
  - `q` / `esc` — quit

- **Error screen**
  - `q` — quit
  - `esc` — return to the input screen

## Clipboard fallback

If neither `xclip` nor `wl-copy` is available on `PATH`, the `c` action writes
the optimized prompt to a temporary file and shows a message like:

```
Copied to /tmp/impromptu-XXXX.txt; use `cat /tmp/impromptu-XXXX.txt` to paste
```

## Development

```bash
make build   # builds bin/impromptu
make test    # run all tests
make vet     # run go vet
make clean   # remove bin/
```

Run the development build directly with:

```bash
make run
```
