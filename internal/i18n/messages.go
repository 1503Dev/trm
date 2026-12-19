package i18n

// messages holds every user-visible string. The daemon does not contain any
// localized text; it sends error codes that clients translate with T.
var messages = map[Language]map[string]string{
	English: {
		"help.root": `trm - multi-terminal session manager

Usage:
  trm <command> [arguments]
  trm -c                          Print the current session name
  trm -v, --version               Print the version

Commands:
  new, n [name] [command...]      Create a new session
  attach, a [-h|-v|--horizontal|--vertical] <name>...     Attach to one or more sessions
  list, ls, l                     List sessions
  terminate, t <name>             Terminate a session
  detach, d                        Detach from the current session
  help                            Show this help

New:
  If name is omitted, a number starting from 0 is assigned.
  Use "-" as the name to auto-number while also giving a command.
  The command is run by the shell; quote it as one argument when needed:
    trm new build "go test ./..."

Attach:
  -h, --horizontal  horizontal split (panes side by side)
  -v, --vertical    vertical split (panes stacked)
  Ctrl+\ detaches and returns the session to the background.
  Ctrl+] or clicking a pane switches focus in split mode.
  Drag a divider with the left mouse button to resize adjacent panes.
  Termux: tap a divider, then tap its new position or swipe vertically.
  Swipe up to move up/left, down to move down/right. Esc cancels a tap.
`,

		"session.current": "Current session: %s",

		"err.unknownCommand":   "unknown command %q (try 'trm help')",
		"err.unknownFlag":      "unknown option %q",
		"err.invalidName":      "invalid session name %q (must not start with '-' or contain whitespace/control characters)",
		"err.tooManyArgs":      "too many arguments",
		"err.conflictingSplit": "options -h and -v cannot be used together",
		"err.splitRequired":    "use -h or -v when attaching to multiple sessions",
		"err.attachNoNames":    "attach requires at least one session name",
		"err.terminateNoName":  "terminate requires a session name",
		"err.duplicateName":    "session %q is specified more than once",
		"err.sessionExists":    "session %q already exists",
		"err.sessionNotFound":  "session %q not found",
		"err.attachNotTTY":     "attach requires an interactive terminal",
		"err.terminalTooSmall": "terminal is too small",
		"err.daemonStart":      "failed to start trm daemon: %v",
		"err.daemonConnect":    "failed to connect to trm daemon: %v",
		"err.connectionLost":   "connection to trm daemon lost: %v",
		"err.spawn":            "failed to start session: %v",
		"err.internal":         "internal error: %v",
		"err.auth":             "authentication with trm daemon failed",
		"err.viewsChanged":     "the session list changed, please try again",
		"err.unavailable":      "trm daemon is shutting down, please try again",
		"err.noParent":         "session %q has no attached parent trm",
		"err.noCurrentSession": "not inside a trm session",
		"err.startTerminal":    "failed to start terminal interface: %v",
		"err.unknown":          "unknown error",

		"new.created":          "Created session %q.",
		"terminate.done":       "Terminated session %q.",
		"list.empty":           "No sessions.",
		"list.header.name":     "NAME",
		"list.header.size":     "SIZE",
		"list.header.attached": "ATTACHED",
		"list.header.created":  "CREATED",
		"list.header.command":  "COMMAND",

		"status.focus":    "focus: %s",
		"status.next":     "Ctrl+] next pane",
		"status.resize":   "Tap target or swipe up/down | Esc cancel",
		"status.detach":   `Ctrl+\ detach`,
		"status.tooSmall": "terminal too small",

		"attach.detached":     "Detached.",
		"attach.sessionEnded": "Session %q ended.",
		"attach.allEnded":     "All sessions ended.",
	},

	ChineseSimplified: {
		"help.root": `trm - 多终端会话管理器

用法:
  trm <命令> [参数]
  trm -c                          显示当前会话名称
  trm -v, --version               显示版本

命令:
  new, n [名称] [命令...]          新建会话
  attach, a [-h|-v] <名称>...      进入一个或多个会话
  list, ls, l                      查看会话列表
  terminate, t <名称>              终止会话
  help                             显示本帮助

新建:
  名称留空时，从 0 开始自动分配数字。
  名称写 "-" 可在自动编号的同时指定初始命令。
  命令由 shell 执行；需要时请把整条命令作为一个参数加引号：
    trm new build "go test ./..."

进入:
  -h  水平分屏（左右并排）
  -v  垂直分屏（上下排列）
  Ctrl+\ 分离会话并返回后台。
  分屏时按 Ctrl+] 或点击窗格切换焦点。
  按住鼠标左键拖动分割线可调整相邻窗格的大小。
  Termux：点击分割线后点击目标位置，或上下滑动微调。上滑向上/左，下滑向下/右。
`,

		"session.current": "Current session: %s",

		"err.unknownCommand":   "未知命令 %q（试试 'trm help'）",
		"err.unknownFlag":      "未知选项 %q",
		"err.invalidName":      "会话名称 %q 无效（不能以 - 开头，不能包含空白或控制字符）",
		"err.tooManyArgs":      "参数过多",
		"err.conflictingSplit": "-h 和 -v 不能同时使用",
		"err.splitRequired":    "进入多个会话时需要使用 -h 或 -v",
		"err.attachNoNames":    "attach 至少需要一个会话名称",
		"err.terminateNoName":  "terminate 需要一个会话名称",
		"err.duplicateName":    "会话 %q 被重复指定",
		"err.sessionExists":    "会话 %q 已存在",
		"err.sessionNotFound":  "找不到会话 %q",
		"err.attachNotTTY":     "attach 需要在交互式终端中运行",
		"err.terminalTooSmall": "终端窗口太小",
		"err.daemonStart":      "启动 trm 守护进程失败：%v",
		"err.daemonConnect":    "连接 trm 守护进程失败：%v",
		"err.connectionLost":   "与 trm 守护进程的连接中断：%v",
		"err.spawn":            "启动会话失败：%v",
		"err.internal":         "内部错误：%v",
		"err.auth":             "trm 守护进程认证失败",
		"err.viewsChanged":     "会话列表发生变化，请重试",
		"err.unavailable":      "trm 守护进程正在退出，请重试",
		"err.noParent":         "会话 %q 没有已连接的父 trm",
		"err.noCurrentSession": "当前不在 trm 会话中",
		"err.startTerminal":    "启动终端界面失败：%v",
		"err.unknown":          "未知错误",

		"new.created":          "已创建会话 %q。",
		"terminate.done":       "已终止会话 %q。",
		"list.empty":           "暂无会话。",
		"list.header.name":     "名称",
		"list.header.size":     "大小",
		"list.header.attached": "已连接",
		"list.header.created":  "创建时间",
		"list.header.command":  "命令",

		"status.focus":    "焦点：%s",
		"status.next":     "Ctrl+] 切换窗格",
		"status.resize":   "点击目标或上下滑动 | Esc 取消",
		"status.detach":   `Ctrl+\ 分离`,
		"status.tooSmall": "终端窗口太小",

		"attach.detached":     "已分离。",
		"attach.sessionEnded": "会话 %q 已结束。",
		"attach.allEnded":     "所有会话已结束。",
	},
}
