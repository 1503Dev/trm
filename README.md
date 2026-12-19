# trm
Multi-terminal session manager

## Usage
```bash
trm - multi-terminal session manager

Usage:                                                                            trm <command> [arguments]
  trm -c                          Print the current session name
  trm -v, --version               Print the version

Commands:                                                                         new, n [name] [command...]      Create a new session
  attach, a [-h|-v|--horizontal|--vertical] <name>...     Attach to one or more sessions
  list, ls, l                     List sessions
  terminate, t <name>             Terminate a session
  help                            Show this help

New:
  If name is omitted, a number starting from 0 is assigned.
  Use "-" as the name to auto-number while also giving a command.
  The command is run by the shell; quote it as one argument when needed:
    trm new build "go test ./..."

Attach:
  -h  horizontal split (panes side by side)
  -v  vertical split (panes stacked)
  Ctrl+\ detaches and returns the session to the background.
  Ctrl+] or clicking a pane switches focus in split mode.
  trm detach (d) detaches from the current session without terminating it.
  Drag a divider with the left mouse button to resize adjacent panes.
  Termux: tap a divider, then tap its new position or swipe vertically.
  Swipe up to move up/left, down to move down/right. Esc cancels a tap.
```

## Gallery
![screenshot-termux](.assets/shot-termux.jpg)
![screenshot-windows](.assets/shot-windows.png)

## Build
- Build all platforms
```bash
./build.sh
```
```bash
./build.bat
```
- Build current platform
```bash
./build-platform.sh
```
```bash
./build-platform.bat
```

## Generative AI Use Statement
DeepSeek v4.1 Flash 1214 > 85%
GPT-6.3 Astra < 15%

## License
Apache 2.0 License