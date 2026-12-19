// Package cli implements the trm command-line interface.
package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/mattn/go-runewidth"
	"golang.org/x/term"

	"1503dev/trm/internal/attach"
	"1503dev/trm/internal/client"
	"1503dev/trm/internal/i18n"
	"1503dev/trm/internal/protocol"
	"1503dev/trm/internal/uierr"
)

// Version is the application version.
const Version = "1.0.2"

func versionLine() string {
	return "v" + Version
}

// Run executes the CLI with the arguments following the program name.
func Run(args []string) int {
	if len(args) == 0 {
		printHelp(os.Stderr)
		return 1
	}

	switch args[0] {
	case "help", "-h", "--help":
		printHelp(os.Stdout)
		return 0
	case "-v", "--version":
		if len(args) > 1 {
			fmt.Fprintln(os.Stderr, i18n.T("err.tooManyArgs"))
			return 1
		}
		fmt.Fprintln(os.Stdout, versionLine())
		return 0
	case "-c":
		if len(args) > 1 {
			fmt.Fprintln(os.Stderr, i18n.T("err.tooManyArgs"))
			return 1
		}
		name := os.Getenv("TRM_SESSION")
		if name == "" {
			fmt.Fprintln(os.Stderr, i18n.T("err.noCurrentSession"))
			return 1
		}
		fmt.Fprintln(os.Stdout, i18n.T("session.current", name))
		return 0
	case "new", "n":
		return cmdNew(args[1:])
	case "attach", "a":
		return cmdAttach(args[1:])
	case "detach", "detatch", "d":
		return cmdDetach(args[1:])
	case "list", "ls", "l":
		return cmdList(args[1:])
	case "terminate", "t":
		return cmdTerminate(args[1:])
	default:
		fmt.Fprintln(os.Stderr, i18n.T("err.unknownCommand", args[0]))
		return 1
	}
}

// printHelp writes the current session, when there is one, immediately before
// the help text.
func printHelp(w io.Writer) {
	if name := os.Getenv("TRM_SESSION"); name != "" {
		fmt.Fprintln(w, i18n.T("session.current", name))
	}
	fmt.Fprint(w, i18n.T("help.root"))
}

func cmdNew(args []string) int {
	name := ""
	var commandParts []string
	if len(args) > 0 {
		if args[0] != "-" && args[0] != "" {
			name = args[0]
		}
		commandParts = args[1:]
	}
	if name != "" && !protocol.ValidName(name) {
		fmt.Fprintln(os.Stderr, i18n.T("err.invalidName", name))
		return 1
	}
	command := strings.Join(commandParts, " ")
	cols, rows := currentSize()
	dir, _ := os.Getwd()

	req := &protocol.Message{
		Type:    protocol.TypeRequest,
		Op:      protocol.OpNew,
		Name:    name,
		Command: command,
		Dir:     dir,
		Env:     os.Environ(),
		Cols:    cols,
		Rows:    rows,
	}

	var (
		resp *protocol.Message
		err  error
	)
	const attempts = 3
	for attempt := 0; attempt < attempts; attempt++ {
		if err = client.Ensure(); err != nil {
			fmt.Fprintln(os.Stderr, i18n.T("err.daemonStart", err))
			return 1
		}
		resp, err = client.Request(req)
		if err == nil {
			if resp.OK {
				break
			}
			if resp.ErrCode == protocol.ErrShuttingDown && attempt < attempts-1 {
				time.Sleep(100 * time.Millisecond)
				continue
			}
			break
		}
		if attempt < attempts-1 {
			time.Sleep(50 * time.Millisecond)
			continue
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, i18n.T("err.daemonConnect", err))
		return 1
	}
	if !resp.OK {
		fmt.Fprintln(os.Stderr, uierr.Describe(resp, name))
		return 1
	}
	fmt.Fprintln(os.Stdout, i18n.T("new.created", resp.Name))
	return 0
}

func cmdList(args []string) int {
	if len(args) > 0 {
		fmt.Fprintln(os.Stderr, i18n.T("err.tooManyArgs"))
		return 1
	}
	resp, err := client.Request(&protocol.Message{Type: protocol.TypeRequest, Op: protocol.OpList})
	if err != nil {
		if errors.Is(err, client.ErrNoDaemon) {
			fmt.Fprintln(os.Stdout, i18n.T("list.empty"))
			return 0
		}
		fmt.Fprintln(os.Stderr, i18n.T("err.daemonConnect", err))
		return 1
	}
	if !resp.OK {
		fmt.Fprintln(os.Stderr, uierr.Describe(resp, ""))
		return 1
	}
	if len(resp.Sessions) == 0 {
		fmt.Fprintln(os.Stdout, i18n.T("list.empty"))
		return 0
	}

	rows := make([][]string, 0, len(resp.Sessions)+1)
	rows = append(rows, []string{
		i18n.T("list.header.name"),
		i18n.T("list.header.size"),
		i18n.T("list.header.attached"),
		i18n.T("list.header.created"),
		i18n.T("list.header.command"),
	})
	sanitize := strings.NewReplacer("\n", " ", "\r", " ", "\t", " ")
	for _, s := range resp.Sessions {
		created := "-"
		if !s.Created.IsZero() {
			created = s.Created.Local().Format("2006-01-02 15:04")
		}
		rows = append(rows, []string{
			s.Name,
			fmt.Sprintf("%dx%d", s.Cols, s.Rows),
			fmt.Sprintf("%d", s.Attached),
			created,
			sanitize.Replace(s.Command),
		})
	}

	widths := make([]int, len(rows[0]))
	for _, row := range rows {
		for i, cell := range row {
			if i >= len(widths) {
				continue
			}
			if w := runewidth.StringWidth(cell); w > widths[i] {
				widths[i] = w
			}
		}
	}
	for _, row := range rows {
		var b strings.Builder
		for i, cell := range row {
			if i == len(row)-1 {
				b.WriteString(cell)
				break
			}
			b.WriteString(cell)
			b.WriteString(strings.Repeat(" ", widths[i]-runewidth.StringWidth(cell)+2))
		}
		fmt.Fprintln(os.Stdout, strings.TrimRight(b.String(), " "))
	}
	return 0
}

func cmdTerminate(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, i18n.T("err.terminateNoName"))
		return 1
	}
	if len(args) > 1 {
		fmt.Fprintln(os.Stderr, i18n.T("err.tooManyArgs"))
		return 1
	}
	name := args[0]
	if !protocol.ValidName(name) {
		fmt.Fprintln(os.Stderr, i18n.T("err.invalidName", name))
		return 1
	}

	resp, err := client.Request(&protocol.Message{
		Type: protocol.TypeRequest,
		Op:   protocol.OpTerminate,
		Name: name,
	})
	if err != nil {
		if errors.Is(err, client.ErrNoDaemon) {
			fmt.Fprintln(os.Stderr, i18n.T("err.sessionNotFound", name))
			return 1
		}
		fmt.Fprintln(os.Stderr, i18n.T("err.daemonConnect", err))
		return 1
	}
	if !resp.OK {
		fmt.Fprintln(os.Stderr, uierr.Describe(resp, name))
		return 1
	}
	fmt.Fprintln(os.Stdout, i18n.T("terminate.done", name))
	return 0
}

func cmdAttach(args []string) int {
	var names []string
	hasH, hasV := false, false
	for _, arg := range args {
		switch arg {
		case "-h", "--horizontal":
			hasH = true
		case "-v", "--vertical":
			hasV = true
		default:
			if strings.HasPrefix(arg, "-") {
				fmt.Fprintln(os.Stderr, i18n.T("err.unknownFlag", arg))
				return 1
			}
			names = append(names, arg)
		}
	}
	if len(names) == 0 {
		fmt.Fprintln(os.Stderr, i18n.T("err.attachNoNames"))
		return 1
	}
	if hasH && hasV {
		fmt.Fprintln(os.Stderr, i18n.T("err.conflictingSplit"))
		return 1
	}
	dir := attach.SplitNone
	inTRM := os.Getenv("TRM_SESSION") != ""
	switch {
	case hasH:
		dir = attach.SplitHorizontal
	case hasV:
		dir = attach.SplitVertical
	case len(names) > 1:
		width, height := currentSize()
		if width >= height {
			dir = attach.SplitHorizontal
		} else {
			dir = attach.SplitVertical
		}
	}

	seen := make(map[string]bool, len(names))
	for _, name := range names {
		if !protocol.ValidName(name) {
			fmt.Fprintln(os.Stderr, i18n.T("err.invalidName", name))
			return 1
		}
		if seen[name] {
			fmt.Fprintln(os.Stderr, i18n.T("err.duplicateName", name))
			return 1
		}
		seen[name] = true
	}

	if inTRM {
		return openInParent(os.Getenv("TRM_SESSION"), names, dir)
	}
	return attach.Run(names, dir)
}

func cmdDetach(args []string) int {
	if len(args) != 0 {
		fmt.Fprintln(os.Stderr, i18n.T("err.tooManyArgs"))
		return 1
	}
	current := os.Getenv("TRM_SESSION")
	if current == "" {
		fmt.Fprintln(os.Stderr, i18n.T("err.noCurrentSession"))
		return 1
	}
	resp, err := client.Request(&protocol.Message{Type: protocol.TypeRequest, Op: protocol.OpDetach, Current: current})
	if err != nil {
		if errors.Is(err, client.ErrNoDaemon) {
			fmt.Fprintln(os.Stderr, i18n.T("err.noParent", current))
		} else {
			fmt.Fprintln(os.Stderr, i18n.T("err.daemonConnect", err))
		}
		return 1
	}
	if !resp.OK {
		fmt.Fprintln(os.Stderr, uierr.Describe(resp, current))
		return 1
	}
	return 0
}

// openInParent asks the trm client displaying current to replace its focused
// pane with names instead of starting a nested full-screen trm inside the
// current session.
func openInParent(current string, names []string, dir attach.Direction) int {
	split := protocol.SplitDefault
	switch dir {
	case attach.SplitHorizontal:
		split = protocol.SplitHorizontal
	case attach.SplitVertical:
		split = protocol.SplitVertical
	}
	resp, err := client.Request(&protocol.Message{
		Type:      protocol.TypeRequest,
		Op:        protocol.OpOpen,
		Current:   current,
		OpenNames: names,
		Split:     split,
	})
	if err != nil {
		if errors.Is(err, client.ErrNoDaemon) {
			fmt.Fprintln(os.Stderr, i18n.T("err.noParent", current))
			return 1
		}
		fmt.Fprintln(os.Stderr, i18n.T("err.daemonConnect", err))
		return 1
	}
	if !resp.OK {
		fmt.Fprintln(os.Stderr, uierr.Describe(resp, current))
		return 1
	}
	return 0
}

func currentSize() (int, int) {
	for _, f := range []*os.File{os.Stdin, os.Stdout, os.Stderr} {
		if term.IsTerminal(int(f.Fd())) {
			if w, h, err := term.GetSize(int(f.Fd())); err == nil && w > 0 && h > 0 {
				return w, h
			}
		}
	}
	return 80, 24
}
