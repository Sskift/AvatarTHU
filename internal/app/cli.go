package app

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func Main(args []string) (code int) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintln(os.Stderr, safeError(r))
			code = 1
		}
	}()
	if len(args) == 0 || args[0] == "--help" || args[0] == "help" {
		printHelp()
		return 0
	}
	if args[0] == "--version" || args[0] == "version" {
		fmt.Println("AvatarTHU " + Version + " (Go native)")
		return 0
	}
	a := New(ctx, "")
	if args[0] == "daemon" {
		f := flag.NewFlagSet("daemon", flag.ContinueOnError)
		root := f.String("home", "", "数据目录")
		only := f.Bool("keepalive-only", false, "只保活，不同步课程或处理作业")
		check(f.Parse(args[1:]))
		ensure(f.NArg() == 0, "daemon 不接受位置参数")
		if *root != "" {
			a = New(ctx, *root)
		}
		mkdir(filepath.Join(a.Root, "logs"))
		p := filepath.Join(a.Root, "logs", "daemon.log")
		if st, e := os.Stat(p); e == nil && st.Size() > 10<<20 {
			_ = os.Remove(p + ".1")
			check(os.Rename(p, p+".1"))
		}
		log, e := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		check(e)
		defer log.Close()
		os.Stdout, os.Stderr = log, log
		fmt.Println(stamp(), "启动 AvatarTHU", Version)
		a.daemonMode(*only || boolean(a.config(), "keepalive_only"))
		return 0
	}
	mkdir(a.Root)
	switch args[0] {
	case "init":
		f := flag.NewFlagSet("init", flag.ContinueOnError)
		noLogin := f.Bool("no-login", false, "稍后登录")
		noStart := f.Bool("no-start", false, "暂不启动后台")
		check(f.Parse(args[1:]))
		a.init(*noLogin, *noStart)
	case "configure":
		a.configure(args[1:])
	case "ccswitch":
		if len(args) == 3 {
			id := args[2]
			if id == "--follow" {
				id = ""
			}
			a.selectCCSwitch(args[1], id)
		} else {
			ensure(len(args) == 1, "用法：avatarthu ccswitch [claude|codex 配置ID|--follow]")
		}
		fmt.Println(string(jsonBytes(a.ccSwitchCatalog())))
	case "status":
		a.status()
	case "app":
		f := flag.NewFlagSet("app", flag.ContinueOnError)
		view := f.String("view", "overview", "overview、courses、files、artifacts 或 settings")
		task := f.String("task", "", "作业编号")
		editor := f.Bool("editor", false, "在 App 中编辑报告")
		check(f.Parse(args[1:]))
		ensure(f.NArg() == 0, "用法：avatarthu app [--view 页面] [--task 作业编号] [--editor]")
		a.openDesktop(*task, *editor, *view)
	case "ignore":
		ensure(len(args) >= 2, "用法：avatarthu ignore 作业编号 [--reason 原因]")
		f := flag.NewFlagSet("ignore", flag.ContinueOnError)
		reason := f.String("reason", "本人确认无需提交", "忽略原因")
		check(f.Parse(args[2:]))
		ensure(f.NArg() == 0, "用法：avatarthu ignore 作业编号 [--reason 原因]")
		a.ignoreTask(args[1], *reason)
		fmt.Println("已忽略这份作业，后续同步不会重新排队；历史产物和记录保留。")
	case "restore":
		ensure(len(args) == 2, "用法：avatarthu restore 作业编号")
		a.restoreTask(args[1])
		fmt.Println("这份作业已恢复；材料有变化时会重新核对，历史产物和记录保留。")
	case "files":
		ensure(len(args) == 2, "用法：avatarthu files 作业编号")
		fmt.Println(a.submissionFolder(args[1]))
	case "export":
		ensure(len(args) >= 2, "用法：avatarthu export 作业编号 [--artifact 文件名]")
		f := flag.NewFlagSet("export", flag.ContinueOnError)
		artifact := f.String("artifact", "", "只导出指定产物，例如完整项目 ZIP")
		check(f.Parse(args[2:]))
		ensure(f.NArg() == 0, "用法：avatarthu export 作业编号 [--artifact 文件名]")
		fmt.Println(a.exportSubmission(args[1], *artifact))
	case "web":
		f := flag.NewFlagSet("web", flag.ContinueOnError)
		noOpen := f.Bool("no-open", false, "只输出工作台地址")
		check(f.Parse(args[1:]))
		ensure(f.NArg() == 0, "用法：avatarthu web [--no-open]")
		a.openLocalWeb("", *noOpen, true)
	case "edit":
		f := flag.NewFlagSet("edit", flag.ContinueOnError)
		noOpen := f.Bool("no-open", false, "只输出编辑页地址")
		exportHTML := f.Bool("export-html", false, "导出单文件 HTML 审阅稿")
		check(f.Parse(args[1:]))
		ensure(f.NArg() <= 1, "用法：avatarthu edit [--no-open] [作业编号]")
		if *exportHTML {
			ensure(f.NArg() == 1, "用法：avatarthu edit --export-html 作业编号")
			st := readMap(a.taskPath(f.Arg(0)))
			ensure(len(st) > 0, "找不到这份作业")
			defer a.lock("editor-"+f.Arg(0), true)()
			fmt.Println(a.exportReportHTML(st))
		} else {
			a.openEditor(f.Arg(0), *noOpen)
		}
	case "doctor":
		okay := true
		for _, r := range a.inspectPair(a.pairing()) {
			usage := "当前分工需要"
			if !boolean(r, "required") {
				usage = "当前分工未选用"
			}
			fmt.Printf("%s（%s）：%s %s\n  %s\n", str(r, "tool"), usage, str(r, "reason"), str(r, "version"), str(r, "action"))
			okay = okay && (!boolean(r, "required") || boolean(r, "usable"))
		}
		if !okay {
			return 1
		}
	case "retry":
		f := flag.NewFlagSet("retry", flag.ContinueOnError)
		tool := f.String("tool", "", "claude 或 codex")
		check(f.Parse(args[1:]))
		a.retryTool(*tool)
	case "reconnect":
		ensure(len(args) == 2 && args[1] == "lark", "用法：avatarthu reconnect lark")
		a.reconnectLark()
	case "resend":
		ensure(len(args) == 2, "用法：avatarthu resend 作业编号")
		a.resendReview(args[1])
	case "tools":
		printTools()
	case "login":
		provider := "thu"
		rest := args[1:]
		if len(rest) > 0 && !strings.HasPrefix(rest[0], "-") {
			provider = rest[0]
			rest = rest[1:]
		}
		f := flag.NewFlagSet("login", flag.ContinueOnError)
		importOnly := f.Bool("import-only", false, "只导入 macOS Chrome 会话")
		noStart := f.Bool("no-start", false, "登录飞书后暂不启动后台")
		profile := f.String("profile", "", "固定使用的 Lark CLI profile，不改变全局默认配置")
		check(f.Parse(rest))
		if provider == "thu" {
			a.loginTHU(*importOnly)
		} else if provider == "lark" {
			ensure(!*importOnly, "--import-only 只适用于网络学堂")
			a.loginLark(*noStart, *profile)
		} else {
			panic(fmt.Errorf("登录对象应是 thu 或 lark"))
		}
	case "notifications":
		ensure(len(args) == 2 && (args[1] == "on" || args[1] == "off"), "用法：avatarthu notifications on|off")
		if args[1] == "on" {
			a.loginLark(false, "")
		} else {
			func() {
				defer a.lock("settings", true)()
				cfg := a.config()
				cfg["lark_enabled"] = false
				a.saveConfig(cfg)
			}()
			fmt.Println("已关闭飞书推送，后台将在 15 秒内停止回调连接；继续本地归档和复审。")
		}
	case "keepalive":
		action := "status"
		if len(args) > 1 {
			action = args[1]
		}
		if action == "exchange" {
			ensure(len(args) == 2, "exchange 不接受额外参数")
			b, err := io.ReadAll(io.LimitReader(os.Stdin, 2<<20+1))
			check(err)
			ensure(len(b) <= 2<<20, "会话数据过大")
			fmt.Println(string(jsonBytes(a.exchangeKeepalive(parseMap(b)))))
			return 0
		}
		ensure(len(args) <= 2 && (action == "status" || action == "run"), "用法：avatarthu keepalive status|run")
		state := readMap(filepath.Join(filepath.Dir(a.session()), "keepalive-status.json"))
		if action == "run" {
			state = a.keepalive(true, true)
		}
		fmt.Println(string(jsonBytes(state)))
		if action == "run" && str(state, "state") != "valid" {
			return 1
		}
	case "run":
		f := flag.NewFlagSet("run", flag.ContinueOnError)
		syncOnly := f.Bool("sync-only", false, "只扫描下载")
		tick := f.Bool("tick", false, "仅在到期时扫描")
		task := f.String("task", "", "只处理指定作业")
		check(f.Parse(args[1:]))
		if !a.run(*tick, *syncOnly, *task) {
			return 1
		}
	case "revise":
		ensure(len(args) >= 2, "用法：avatarthu revise 作业编号 --feedback 修改意见")
		f := flag.NewFlagSet("revise", flag.ContinueOnError)
		feedback := f.String("feedback", "", "修改意见")
		check(f.Parse(args[2:]))
		ensure(strings.TrimSpace(*feedback) != "", "修改意见不能为空")
		defer a.lock(args[1], true)()
		st := readMap(a.taskPath(args[1]))
		switch str(st, "status") {
		case "awaiting", "needs_student", "approval_invalid":
		default:
			panic(fmt.Errorf("此作业当前不能接收新修改"))
		}
		a.queueRevision(st, *feedback)
		fmt.Println("修改已排队，后台下一分钟开始处理；也可运行 avatarthu run。")
	case "service":
		ensure(len(args) == 2, "用法：avatarthu service start|stop|status")
		switch args[1] {
		case "start":
			a.serviceStart()
		case "stop":
			a.serviceStop()
		case "status":
			a.status()
		default:
			panic(fmt.Errorf("未知服务操作"))
		}
	case "menubar":
		action := "status"
		if len(args) == 2 {
			action = args[1]
		}
		ensure(len(args) <= 2, "用法：avatarthu menubar start|stop|status")
		a.menubarCommand(action)
	case "uninstall":
		a.serviceStop()
		a.stopMenubar()
	default:
		panic(fmt.Errorf("未知命令 %s，运行 avatarthu --help", args[0]))
	}
	return 0
}
func duration(raw string) int {
	m := regexp.MustCompile(`^\s*(\d+(?:\.\d+)?)\s*([smhd]?)\s*$`).FindStringSubmatch(strings.ToLower(raw))
	ensure(m != nil, "轮询间隔请写 30m、12h 或 1d")
	n, e := strconv.ParseFloat(m[1], 64)
	check(e)
	unit := m[2]
	if unit == "" {
		unit = "h"
	}
	n *= map[string]float64{"s": 1, "m": 60, "h": 3600, "d": 86400}[unit]
	ensure(n >= 60 && n <= 365*86400, "轮询间隔应在 1 分钟至 365 天之间")
	return int(n)
}
func (a *App) configure(args []string) {
	f := flag.NewFlagSet("configure", flag.ContinueOnError)
	mode := f.String("mode", "", "兼容旧版：主写-复审，如 claude-codex")
	writer := f.String("writer", "", "主写 harness：claude 或 codex")
	reviewer := f.String("reviewer", "", "复审 harness：claude 或 codex")
	poll := f.String("poll-interval", "", "30m、12h、1d")
	remoteHost := f.String("keepalive-host", "", "通过已有 SSH 主机保活；空值关闭")
	remoteBinary := f.String("keepalive-binary", "", "远端原生程序的路径，不含空格或 shell 字符")
	only := f.Bool("keepalive-only", false, "后台只保活，不同步课程或处理作业；重启后台生效")
	rounds := f.Int("max-review-rounds", -1, "每版最多复审轮数，0 为不限")
	check(f.Parse(args))
	ensure(f.NArg() == 0, "configure 不接受位置参数，请用 --writer / --reviewer 选择 harness")
	rolesChanged := false
	f.Visit(func(v *flag.Flag) {
		if v.Name == "writer" {
			ensure(validHarness(*writer), "主写 harness 只支持 claude 或 codex")
			rolesChanged = true
		}
		if v.Name == "reviewer" {
			ensure(validHarness(*reviewer), "复审 harness 只支持 claude 或 codex")
			rolesChanged = true
		}
	})
	changes := M{}
	if *mode != "" {
		ensure(!rolesChanged, "--mode 不能与 --writer / --reviewer 混用")
		*writer, *reviewer = configuredHarnesses(M{"review_mode": *mode})
		rolesChanged = true
	}
	if *poll != "" {
		changes["poll_interval_seconds"] = duration(*poll)
	}
	f.Visit(func(v *flag.Flag) {
		if v.Name == "max-review-rounds" {
			ensure(*rounds >= 0, "复审轮数不能为负数")
			changes["max_review_rounds"] = *rounds
		}
	})
	func() {
		defer a.lock("settings", true)()
		cfg := a.config()
		remote := M{}
		merge(remote, obj(cfg, "keepalive_remote"))
		f.Visit(func(v *flag.Flag) {
			switch v.Name {
			case "keepalive-host":
				remote["host"] = *remoteHost
			case "keepalive-binary":
				remote["binary"] = *remoteBinary
			case "keepalive-only":
				changes["keepalive_only"] = *only
			}
		})
		if str(remote, "host") != "" {
			remoteKeepaliveArgs(remote)
		}
		if len(remote) > 0 {
			changes["keepalive_remote"] = remote
		}
		if rolesChanged {
			// Fill only the unchanged role from the previous configuration.
			roles := M{}
			merge(roles, cfg)
			if *writer != "" {
				roles["writer_harness"] = *writer
			}
			if *reviewer != "" {
				roles["reviewer_harness"] = *reviewer
			}
			w, r := configuredHarnesses(roles)
			merge(changes, M{"writer_harness": w, "reviewer_harness": r, "review_mode": w + "-" + r})
		}
		merge(cfg, changes)
		configuredHarnesses(cfg)
		for _, tool := range []string{"claude", "codex"} {
			if p := findExecutable(tool, ""); p != "" {
				cfg[tool+"_cli"] = p
			}
		}
		a.saveConfig(cfg)
	}()
	p := a.pairing()
	fmt.Printf("主写：%s；复审：%s；分别使用各自 CLI 默认模型。\n课程轮询：每 %g 小时；同一进程每 10 分钟保活。\n每版复审上限：%d（0 为不限）。\n", str(p, "writer"), str(p, "reviewer"), float64(number(a.config(), "poll_interval_seconds", 43200))/3600, number(p, "max_review_rounds", 3))
	if len(changes) > 0 {
		fmt.Println("设置已保存；轮询下一次调度生效，主写和复审 harness 从下一版作业开始，当前版本保留原分工。")
	}
}
func (a *App) status() {
	fmt.Printf("AvatarTHU %s · Go native\n数据目录：%s\n后台服务已注册：%t\n", Version, a.Root, a.serviceLoaded())
	h := readMap(a.data("daemon-health.json"))
	fmt.Printf("调度进程：%s PID=%d，更新时间 %s\n", strDefault(h, "state", "未启动"), number(h, "pid", 0), str(h, "time"))
	if problem := daemonProblem(h, time.Now()); problem != "" {
		fmt.Println("调度异常：" + problem)
	}
	if phase := str(h, "phase"); phase != "" {
		if parseTime(str(h, "deadline_at")).IsZero() {
			fmt.Println("当前阶段：" + phase)
		} else {
			fmt.Println("当前阶段：" + phase + "；阶段截止：" + str(h, "deadline_at"))
		}
	}
	if editor := readMap(a.data("editor-server.json")); str(editor, "state") == "unavailable" {
		fmt.Println("报告编辑页：" + str(editor, "error"))
	}
	k := readMap(filepath.Join(filepath.Dir(a.session()), "keepalive-status.json"))
	fmt.Printf("网络学堂：%s · %s\n保活：每 10 分钟；最近检查 %s，最近成功 %s\n", strDefault(k, "state", "尚未检查"), str(k, "message"), str(k, "checked_at"), str(k, "last_success"))
	if source := str(k, "source"); source != "" {
		fmt.Println("保活来源：" + source)
	}
	if problem := str(k, "remote_error"); problem != "" {
		fmt.Println("远端保活：" + problem)
	}
	if boolean(a.config(), "keepalive_only") || str(h, "phase") == "网络学堂保活（独立模式）" {
		fmt.Println("运行模式：仅网络学堂保活；不运行课程扫描、作业处理或飞书监听。")
		return
	}
	fmt.Printf("课程扫描：每 %g 小时；下次 %s\n", float64(number(a.config(), "poll_interval_seconds", 43200))/3600, a.nextScan(readMap(a.data("schedule.json"))).In(beijing).Format(time.RFC3339))
	fmt.Printf("飞书：%t\n", a.enabled())
	if profile := str(a.config(), "lark_profile"); profile != "" {
		fmt.Println("飞书 profile：" + profile)
	}
	for _, name := range []string{"actions", "messages"} {
		if a.enabled() {
			m := readMap(a.data(name + "-health.json"))
			fmt.Printf("%s 连接：%s · %s\n", name, strDefault(m, "state", "未启动"), str(m, "time"))
			if reason := str(m, "reason"); reason != "" {
				fmt.Printf("  %s；连续失败 %d 次，自 %s\n  %s\n  下次重试：%s；手动重连：avatarthu reconnect lark\n", reason, number(m, "consecutive_failures", 0), str(m, "first_failure_at"), str(m, "action"), str(m, "retry_at"))
			}
		}
	}
	p := a.pairing()
	fmt.Printf("主写 %s / 独立复审 %s；模型沿用各自默认配置。\n", str(p, "writer"), str(p, "reviewer"))
	for _, tool := range []string{"claude", "codex"} {
		h := readMap(a.data(tool + "-execution.json"))
		if str(h, "state") == "failed" {
			fmt.Printf("%s 最近执行异常：%s\n  %s；恢复命令：avatarthu retry --tool %s\n", tool, str(h, "reason"), str(h, "action"), tool)
		}
	}
	for _, st := range a.tasks() {
		fmt.Printf("\n%s · %s · r%d · %s\n", str(st, "task_id"), str(st, "title"), number(st, "revision", 1), str(st, "status"))
		if str(st, "status") == "ignored" {
			fmt.Println("  已忽略：" + str(st, "ignored_reason"))
			continue
		}
		if str(st, "error") != "" {
			fmt.Println("  " + safeError(str(st, "error")))
		}
		if str(st, "status") == "needs_student" {
			for _, blocker := range texts(st["blockers"]) {
				fmt.Println("  待补充：" + safeError(blocker))
			}
		}
		if url := str(obj(st, "review_doc"), "url"); url != "" {
			fmt.Println("  云文档：" + url)
		}
		if str(st, "local_review") != "" {
			fmt.Println("  本地审阅：" + str(st, "local_review"))
		}
		if str(st, "submission") != "" {
			folder := filepath.Join(a.outputDir(st), "submission")
			if base := str(st, "assignment_dir"); base != "" && usesAssignmentLayout(base) {
				folder = filepath.Join(assignmentRoot(base), "submission")
			}
			if info, err := os.Lstat(folder); err == nil && info.IsDir() {
				fmt.Println("  最终提交目录：" + folder)
			}
		}
	}
}
func printHelp() {
	fmt.Println(`AvatarTHU — 原生课程助手

avatarthu init [--no-login] [--no-start]   安装命令并初始化
avatarthu login thu|lark                   登录网络学堂；飞书可选
avatarthu login lark --profile NAME        为本项目选择独立的飞书应用配置
avatarthu reconnect lark                   重连本项目的飞书监听
avatarthu resend ID                        补发当前版本作业卡片和审阅文档
avatarthu ccswitch                         查看本机 CC Switch 配置和当前选择
avatarthu ccswitch claude ID               为 AvatarTHU 固定服务商，--follow 恢复跟随
avatarthu configure --writer claude --reviewer codex  分别选择主写和复审 harness
avatarthu configure --reviewer claude      只更换复审 harness；两角色均可选 claude/codex
avatarthu configure --poll-interval 12h     设置课程轮询，保活固定 10 分钟
avatarthu configure --max-review-rounds 3   复审不通过自动重写，0 表示不限
avatarthu export 作业编号                  导出单层提交包，保留已发布版本
avatarthu files 作业编号                   校验最终提交文件夹并输出路径
avatarthu service start|stop|status         管理后台进程
avatarthu menubar start|stop|status         桌面 App 菜单栏
avatarthu run [--sync-only] [--task ID]     立即扫描或处理
avatarthu revise ID --feedback "修改意见"  本地提出修改
avatarthu app [--view VIEW] [--task ID]     打开桌面工作台
avatarthu web [--no-open]                  兼容入口，默认打开 App
avatarthu edit [--no-open] [ID]            编辑报告、局部调用 Agent、提交定稿
avatarthu keepalive status|run              查看或立即保活
avatarthu configure --keepalive-host HOST --keepalive-binary PATH  通过 SSH 保活
avatarthu configure --keepalive-only        后台只保活；重启后台生效
avatarthu notifications on|off              可选飞书推送
avatarthu doctor                           检查两种执行器的安装和登录
avatarthu retry --tool claude|codex        恢复该工具的失败作业，不触发提交
avatarthu tools                            查看外部工具安装方式
avatarthu status                           查看作业、审阅文档和服务状态
avatarthu ignore 作业编号 [--reason 原因]    忽略无需提交的作业，保留历史记录
avatarthu restore 作业编号                  恢复已忽略的作业
avatarthu daemon                           前台运行同一个后台循环
avatarthu daemon --keepalive-only          前台只保活，不处理作业
avatarthu uninstall                        停用服务，保留全部数据`)
}
func printTools() {
	fmt.Println(`AvatarTHU 本身无额外运行依赖，不需要 Python、Go、Node.js 或 Java。

完成作业并交叉复审需要本机 Claude Code 和 Codex CLI：
  Claude Code: https://code.claude.com/docs/en/setup
  Codex CLI:   https://github.com/openai/codex#quickstart
  若已安装 Node.js/npm，可执行：
    npm install -g @anthropic-ai/claude-code @openai/codex
  分别运行 claude / codex 完成登录，再运行 avatarthu doctor。
  两边沿用自己的默认模型配置，AvatarTHU 不更改模型。

网络学堂登录使用已安装的 Chrome；Windows 也可使用 Edge。
不需要 Selenium、ChromeDriver；登录窗口仅在认证时打开。

飞书为可选项。运行 avatarthu login lark 会复用已有 Lark CLI；
若未安装，会通过本机 npm 将 @larksuite/cli 安装在本项目数据目录。
只有此可选安装方式需要 Node.js LTS：https://nodejs.org/

具体作业所需的编译器、LaTeX 或实验软件取决于题目，未安装或无法验证的
部分会作为阻塞事项交给你处理，不会虚构运行结果。`)
}
