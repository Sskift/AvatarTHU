# AvatarTHU

[简体中文](README.md) · **English**

A local assistant that connects Tsinghua Web Learning course materials, assignment work, and your final review.

**Native Go backend with an Electron desktop App.** The workspace, report editor and menu bar share one App. Polling, keepalive and assignment execution stay in the independent Go service. Desktop runtime components are included; users do not install Python, Node.js or Go.

[Download a release](https://github.com/Sskift/AvatarTHU/releases) · [Report an issue](https://github.com/Sskift/AvatarTHU/issues) · [Attribution and licenses](THIRD_PARTY.md)

[First-time setup](#quickstart) · [Copy a setup prompt for your agent](#agent-setup)

[macOS menu bar monitor](#macos-menubar)

## See it in action

These screenshots use a **fictional assignment and fictional review records**. They are not evidence of a completed assignment or a real model review. The card is a local rendering of the application's generated JSON; the document images capture actual Feishu document content. Only product content is shown: no personal names, avatars, student IDs, accounts, private links, or real course materials. See the [screenshot notes](docs/images/README.md).

The current card, document, and CLI messages are primarily in Chinese; this English README does not imply an English application interface.

### 1. Decide what happens next from the card

Check the revision and review status, open the full document, or leave revision instructions. You decide whether to submit.

<img src="docs/images/review-card.png" alt="Feishu review card with revision, independent review status, document link, revision controls, and owner-confirmed submission" width="720">

### 2. Compare the assignment with the results

The cloud document separates the original requirements, numbered instructions, and result table so you can compare the requested work with the current output.

![Assignment requirements and key results in a Feishu cloud document](docs/images/review-document.png)

### 3. Keep deliverables and review history together

Native attachments can be previewed or downloaded. The document ends with each review round's verdict, specific comments, and remaining limitations.

<details>
<summary>Show complete deliverables</summary>

![Complete deliverables and native attachments in the cloud document](docs/images/review-files.png)

</details>

<details>
<summary>Show independent review history</summary>

![Independent review history in the cloud document](docs/images/review-history.png)

</details>

<a id="quickstart"></a>

## First-time setup: from download to background operation

Follow these six steps on a new machine. **You do not need to clone the repository or install Go or Python.** You need your own Web Learning account and the selected writing and review tools installed and signed in (Claude Code, Codex CLI, or both). Initial school login requires Chrome; Windows also supports Edge. Feishu is optional. You can also use the [agent setup prompt](#agent-setup) below.

### 1. Download the right executable

Open [Releases](https://github.com/Sskift/AvatarTHU/releases), choose the newest available release, and expand Assets. Current releases are Alpha prereleases.

| Computer | Archive |
| --- | --- |
| macOS · Apple silicon | `avatarthu-darwin-arm64.tar.gz` |
| macOS · Intel | `avatarthu-darwin-amd64.tar.gz` |
| Windows · Intel / AMD 64-bit | `avatarthu-windows-amd64.zip` |
| Windows · ARM64 | `avatarthu-windows-arm64.zip` |
| Linux · x86_64 | `avatarthu-linux-amd64.tar.gz` |
| Linux · ARM64 / aarch64 | `avatarthu-linux-arm64.tar.gz` |

Use `uname -m` on macOS / Linux, or check **Settings → System → About** on Windows, to identify your architecture. Download `SHA256SUMS` from the same release. Compare the matching entry with `shasum -a 256 FILENAME` on macOS, `sha256sum FILENAME` on Linux, or `Get-FileHash FILENAME -Algorithm SHA256` in PowerShell, then extract the archive.

### 2. Install the command without starting the service

Keep `AvatarTHU.app` beside `avatarthu` in the extracted macOS archive. Initialization installs the desktop workspace and menu bar together. On Windows/Linux, retain the `AvatarTHU/` directory. Users do not install a separate desktop runtime.

Open a terminal in the extracted directory. On macOS / Linux:

```sh
chmod +x avatarthu
./avatarthu init --no-login --no-start
```

Windows PowerShell:

```powershell
.\avatarthu.exe init --no-login --no-start
```

Initialization installs the executable in your user directory and configures the command entry point. Open a new terminal, then use `avatarthu` directly. If a new Windows terminal has not picked up the updated user PATH, sign out and back in, or use the full path printed by the installer. If macOS blocks the downloaded executable, allow it in **System Settings → Privacy & Security**. The current prerelease is not Apple-notarized or Windows code-signed.

In a new terminal, check:

```sh
avatarthu --version
```

This step only installs and initializes the application. Running `init` without flags also signs in and starts the service, which is useful when your tools and configuration are already ready.

### 3. Prepare the writer and reviewer CLIs

Choose the writer and reviewer harness independently, each from Claude Code or Codex CLI. Only selected tools need to be installed and signed in; selecting the same harness for both roles requires only that CLI. Save the choice first with `avatarthu configure --writer claude --reviewer codex`, adjusting each option as desired. Reuse working installations. Run `avatarthu tools` for installation instructions, or see [Required and optional tools](#required-and-optional-tools). Run each selected CLI to complete authentication, exit their interactive sessions, and check:

```sh
avatarthu tools
avatarthu doctor
```

Each CLI marked as required by the current configuration should report “可启动，登录检查通过” (launch and authentication checks passed). This does not validate live quota or complete an assignment. Writing and review use your own CLI accounts and quota. You can still synchronize materials while a CLI is unavailable; leave step 6 for later.

### 4. Choose roles and sign in to Web Learning

```sh
avatarthu configure --writer claude --reviewer codex --poll-interval 12h --max-review-rounds 3
avatarthu login thu
avatarthu keepalive run
```

This selects Claude as writer and Codex as reviewer. Set `--writer` and `--reviewer` independently to `claude` or `codex`; both roles may use the same harness. Replace `12h` with values such as `30m`, `6h`, or `1d`; keepalive remains every 10 minutes. Each CLI keeps its own default model.

On macOS, `login thu` first tries the existing Web Learning session in Chrome. Otherwise, it opens a dedicated AvatarTHU browser window for you to complete SSO and any two-factor authentication. Windows supports Chrome and Edge. Selenium, ChromeDriver, and a separate AutoThu executable are not required.

The `state` returned by `keepalive run` should be `valid`, confirming that the school session works.

### 5. Choose optional Feishu integration and synchronize once

**Local use only:** Feishu is disabled on a fresh installation. Proceed directly to synchronization. To disable it in an existing configuration, run `avatarthu notifications off`.

**Feishu cards and cloud documents:** Run the following command and follow the application setup and account authorization flow. If Lark CLI is missing, the application can install it using a local npm installation. You can also start with local mode if Node.js/npm is not available.

```sh
avatarthu login lark --no-start
```

The `--no-start` flag lets you finish configuration first; omitting it starts the service immediately. Then synchronize:

```sh
avatarthu run --sync-only
avatarthu status
```

Expect “同步完成” (synchronization complete), course materials under `~/.avatarthu/courses/`, and discovered assignments with status `queued`. An empty list is normal if there are no pending assignments. This step downloads materials and **does not start writing or review**. When Feishu is enabled, it also delivers unread announcements and marks them read after saving successful delivery receipts.

### 6. Start the background service and find your first output

```sh
avatarthu service start
avatarthu status
avatarthu keepalive status
```

The service starts processing discovered assignments **without waiting 12 hours**; that interval controls subsequent course scans. On first use, all eligible pending assignments discovered by the scan are processed. To try just one first, leave the service stopped and use `avatarthu run --task TASK_ID` in the foreground. Find the task ID with `status`.

Check `status` again after startup: the scheduler should be `running` and the school session `valid`. With Feishu enabled, the `actions` and `messages` connections should become `ready`. A review-approved assignment enters `awaiting`; open its local review page from `status`, or use its Feishu card to open the cloud document. Work needing your input shows `needs_student`; execution errors show `failed` and an explanation. No new assignments means no new assignment review cards.

Once the service is running, you can close the terminal and the agent that installed it. The operating system starts the service when you sign in. Work pauses during sleep and overdue checks resume after wake. Uploading requires your action on the current revision's card; local mode requires manual submission through the school website.

| First-run issue | What to do |
| --- | --- |
| `avatarthu` command not found | Open a new terminal or use the full path printed during initialization. No additional language runtime is needed. |
| `doctor` fails | Follow the affected CLI's installation, authentication, or version guidance, then rerun `doctor`. |
| School session is not `valid` | Complete `avatarthu login thu`, then run `avatarthu keepalive run`. |
| Service is registered but not running, or a task fails | Check `avatarthu status` and `~/.avatarthu/logs/daemon.log`. Linux background operation requires a working systemd user service. Without one, use `avatarthu daemon` in the foreground; closing that terminal stops it. |
| Feishu connections are not ready | Check logs for permission, authorization, or network errors, then run `avatarthu login lark`. `ready` indicates the listener is connected; actual delivery and callbacks are confirmed by cards and revision feedback. |

<a id="agent-setup"></a>

## Copy a setup prompt for your agent

Copy this entire block to an agent with access to your local terminal, such as Claude Code or Codex. Use the code block's copy button, and optionally edit the preferences below first. The agent can download, install, check, configure, and start AvatarTHU. **You still complete school login, QR scans, two-factor authentication, and system authorization yourself.**

```text
Install and configure AvatarTHU on this computer. Perform the setup rather than only giving instructions.
Project: https://github.com/Sskift/AvatarTHU
First read the current README.en.md (or README.md in Chinese). Use commands supported by the installed version and its help output.

My preferences (defaults for a fresh installation; preserve existing configuration):
- Writer harness: claude (claude / codex)
- Reviewer harness: codex (claude / codex; may match the writer)
- Course polling: 12h; up to 3 review rounds per revision; built-in 10-minute keepalive
- Feishu: disabled (change to enabled for cards and cloud documents sent to me)

Complete these steps in order:
1. Inspect the OS, CPU architecture, existing AvatarTHU, Claude Code, Codex CLI, browser, and optional Lark CLI. Preserve existing data, authentication, default models, assignments, and account bindings; only fill missing parts of an existing setup. If the service is already running, report its status and skip first-time installation, synchronization, and startup.
2. If AvatarTHU is missing, select the newest available non-draft release from this project's GitHub Releases, including prereleases. Download the matching OS/architecture archive, verify it against SHA256SUMS from the same release, and extract it. Do not assume /releases/latest exists, use third-party downloads, or install Python/Go or build from source just to run AvatarTHU.
3. Run the extracted executable with init --no-login --no-start. On macOS, keep AvatarTHU.app beside it so initialization also installs the menu bar component. Check avatarthu --version; use the full installed path if this terminal's PATH has not refreshed. Access data through ~/.avatarthu, or %USERPROFILE%\.avatarthu on Windows. Keep runtime data outside the repository.
4. Run avatarthu tools. Save my chosen writer and reviewer harnesses first; preserve existing settings unless I request changes. Install only the selected Claude Code or Codex CLI tools using their official instructions. Let me authenticate, then run avatarthu doctor; an unselected tool must not block setup. Keep each CLI's default model without changing or comparing models. Do not describe successful tool installation as proof of assignment correctness.
5. For a fresh installation, apply my preferences using avatarthu configure --writer claude --reviewer codex --poll-interval 12h --max-review-rounds 3, adjusting the arguments if I changed the preferences. Preserve existing roles and intervals unless I explicitly request changes. Run avatarthu login thu, then avatarthu keepalive run, and confirm state=valid. I will enter passwords, verification codes, and QR confirmations in the official login interface; do not ask me to paste credentials into chat.
6. If I selected Feishu, run avatarthu login lark --no-start. Reuse authentication or guide me through application setup and authorization, explaining any missing optional dependencies. For local mode on a fresh installation, leave Feishu disabled. Do not change existing Feishu account bindings without my instruction.
7. While the service is stopped, run avatarthu run --sync-only, then inspect the course and task list with avatarthu status. This does not start writing or review. If Feishu is enabled, it delivers unread announcements and marks them read after successful delivery. Do not test real homework submission.
8. Once the selected model CLIs and the school session are ready, run avatarthu service start and check avatarthu status and avatarthu keepalive status. Confirm scheduler=running and school session=valid; with Feishu enabled, also check actions/messages=ready. On macOS, also check avatarthu menubar status and use avatarthu menubar start if needed. The service will process discovered assignments using my CLI quota, then scan at the configured interval. The setup agent does not need to stay open.
9. Report the actual version, installation and data paths, writer/reviewer roles, polling and keepalive intervals, Feishu configuration, service status, any existing review links, and the stop command avatarthu service stop. For blocked steps, report the specific cause and next action without claiming completion. If tools are missing, stop at synchronization-only setup.

Homework submission must wait for my action on the current revision's card. Do not press submit or simulate callbacks. Preserve all independent review comments and never fabricate results to demonstrate successful setup. Do not expose cookies, tokens, application secrets, or private course content.
```

## Required and optional tools

| Feature | External tools |
| --- | --- |
| Scheduling, synchronization, downloads, storage, and local review pages | No additional language runtime |
| Initial Web Learning login or reauthentication | Chrome; Edge is also supported on Windows |
| Writing and independent review | Choose Claude Code or Codex CLI for each role; install and sign in only to selected tools |
| Feishu documents, cards, comments, and callbacks | Optional Lark CLI; reuse an existing installation or install it with npm |
| Compilation, experiments, or report generation for an assignment | Depends on the assignment; unsupported work and verification limits are reported |

Run `avatarthu tools` for installation instructions. `avatarthu doctor` reports both model CLIs, but only tools required by the current selection affect its success. It checks paths, versions, authentication, and required options. Diagnostics distinguish missing executables, authentication failures, quota limits, network problems, insufficient permissions, incompatible versions, and unavailable default configurations.

If Node.js and npm are already available, you can install both CLIs with:

```sh
npm install -g @anthropic-ai/claude-code @openai/codex
claude
codex
avatarthu doctor
```

Alternatively, use the [Claude Code native installer](https://code.claude.com/docs/en/setup) and [official Codex installation instructions](https://github.com/openai/codex#quickstart). AvatarTHU does not require Node.js; it is only needed if you choose npm to install an external CLI.

## One process, separate schedules

```sh
avatarthu configure --poll-interval 12h
avatarthu service start
avatarthu status
avatarthu keepalive status
```

1. **Web Learning keepalive runs every 10 minutes.** It validates the course API and saves refreshed cookies. An existing SSO session in the application's browser profile may restore access. When reauthentication is necessary, it asks you to run `avatarthu login thu`.
2. **Course polling defaults to every 12 hours.** Configure values such as `30m`, `6h`, `12h`, or `1d`, with a one-minute minimum. Failed synchronization is retried after 15 minutes.
3. **Queued revision requests are checked every minute.** They do not wait for the next course scan. Keepalive continues in the same Go process while an assignment is being worked on.
4. **The computer must be awake.** After wake, overdue work is checked against the current time. macOS uses a LaunchAgent; Windows uses the current user's Task Scheduler for startup and recovery. Windows does not need an administrator service or a stored system password, but the user must remain signed in. Linux uses a systemd user service.

`service start` does not launch duplicate processes. `service stop` stops scheduling, keepalive, and Feishu listeners while keeping all data. Use `avatarthu daemon` to run in the foreground.

### Keepalive on an always-on computer

Install the same native CLI version on both computers and verify noninteractive SSH access with a saved, verified host key. On the always-on computer, run `avatarthu configure --keepalive-only`, then `avatarthu service start`. This mode runs only session maintenance, without course scans, assignment execution, Feishu listeners or a workspace server. Windows uses the logged-in user's scheduled task and `%USERPROFILE%\.avatarthu`; no Windows password is stored. `avatarthu daemon --keepalive-only` also runs this mode in the foreground.

On the local computer, set `avatarthu configure --keepalive-host home --keepalive-binary C:/Users/skift/.avatarthu/bin/avatarthu.exe`, then run `avatarthu keepalive run`. The executable path must not contain spaces or shell syntax. The remote process refreshes the school session every 10 minutes, including while the local computer sleeps. The local backend retrieves refreshed cookies over SSH at its maintenance interval and before course access when due; no additional network listener is opened. A missing or expired remote session can accept a locally saved session after validation. Routine exchanges prefer an already valid remote session over stale client cookies.

Complete any required authentication locally with `avatarthu login thu`; the new session is then sent to the remote computer. Pending login updates survive connection failures and retry when SSH returns. If the remote computer is unreachable, local keepalive remains available and records `remote_error`. School-enforced reauthentication still requires the user. `avatarthu keepalive status` reports `source: ssh:home` when the latest session came from home. Disable remote access with `avatarthu configure --keepalive-host ''`; stop the remote process with `avatarthu service stop`. Restart the corresponding service after changing keepalive-only mode.

<a id="macos-menubar"></a>

## Desktop App and menu bar

AvatarTHU uses a native Go backend and an Electron desktop App. Keep `AvatarTHU.app` (macOS) or the `AvatarTHU/` directory (Windows/Linux) alongside the CLI when running `init --no-login --no-start`. The complete distribution includes the desktop runtime; users do not install Node.js, Python or Go.

Run `avatarthu app` or click the menu bar seal to open the workspace directly. On macOS, right-click the seal for task and settings shortcuts. Tasks, courses, files, previews and the report editor share one window. A second instance activates that window. There is no separate status window or browser handoff.

The renderer uses `avatarthu://workspace`; only the Electron main process can authenticate to the loopback Go backend. School sign-in and explicitly selected external Feishu links use the system browser. Closing a window hides it; quitting the App leaves the Go scheduler running. Menu bar startup and backend service startup remain independent. Windows login startup is managed by the App.

The menu bar and window share fresh state. The App watches atomic updates to local state files and pushes changes to the UI. Showing the window, waking the computer, or finishing a control action also refreshes immediately. A five-second local fallback check does not add school polling or model requests. Refreshes preserve unsaved settings, report drafts, and file filters. UI assets ship inside the App, allowing UI updates without interrupting jobs in the Go backend.

The toolbar has one **Sync courses** action. It immediately connects to Web Learning, synchronizes courses, materials, announcements, and assignments, and updates the window when finished. Local status refreshes automatically. Course synchronization runs independently of writing, review, and local edits; repeated requests share the active synchronization. A running assignment keeps its input snapshot. Material changes and remote closures are saved durably and applied when that assignment releases its lock, while other courses and assignments update normally.

The settings view includes service controls, CLI health checks, school login, keepalive checks and failed-task recovery. `avatarthu menubar start|stop|status` remains supported. `avatarthu web` is a compatibility alias for opening the App; `avatarthu edit ID` opens its report editor. `--no-open` remains only for compatibility and diagnostics.

### Sync and switch CC Switch providers

Open **Settings → CC Switch providers** in the desktop app to see the active Claude Code and Codex CLI providers. The list refreshes every five seconds while visible and when the window regains focus. With just the CC Switch desktop app installed, use **Open CC Switch** to change providers.

To change the computer-wide provider from AvatarTHU, install a CC Switch CLI version compatible with your local CC Switch database and make the `cc-switch` executable available. On macOS, use `brew install cc-switch-cli`. Select a provider and click **Switch** to update that CLI's configuration on this computer. New sessions that follow CC Switch use the selection. Each tool keeps its own default model. [CC Switch CLI installation](https://github.com/SaladDay/cc-switch-cli#installation)

To choose a provider just for AvatarTHU, expand **仅为 AvatarTHU 更换配置** in the same panel and select a direct profile with a saved API key. The CC Switch desktop app is sufficient for this option. AvatarTHU saves the provider ID and loads its current settings for each new writer, reviewer or question process. Key rotation takes effect automatically. If the pinned provider is deleted, select another one or return to **跟随 CC Switch**. Use follow mode for official sign-in or proxy routing.

To do the same from the terminal, list the providers and replace `campus` with the provider ID.

```sh
avatarthu ccswitch
avatarthu ccswitch claude campus
avatarthu ccswitch claude --follow
```

## Choose writer and reviewer harnesses

```sh
# Claude writes; Codex reviews independently
avatarthu configure --writer claude --reviewer codex

# The same harness may fill both roles, in fresh sessions
avatarthu configure --writer codex --reviewer codex
avatarthu configure --writer claude --reviewer claude

# Change one role while preserving the other
avatarthu configure --reviewer claude

# Up to 3 review rounds per revision; 0 means unlimited
avatarthu configure --max-review-rounds 3
```

All four combinations are supported. The App settings provide separate writer and reviewer selectors. Changes apply to the next assignment revision; an active revision and interrupted work keep their saved roles. Legacy `--mode claude-codex` / `--mode codex-claude` commands and configuration remain supported. A CLI unused by the current selection and active revisions does not block execution.

Each stage starts a fresh process, session, and working directory. Each CLI uses its own default model configuration. AvatarTHU does not select, compare, or constrain the configured models.

The reviewer receives the original assignment, course materials, and current candidate files. It does not receive the writer's conversation, self-assessment, previous revision feedback, or earlier review verdicts. Memory, additional rule discovery, and external tool integrations are disabled for that session. The reviewer independently reads the requirements, examines the answer and files, and recalculates or runs checks as needed. This isolates the inputs and sessions; each local CLI still operates within its own permissions and execution environment.

If a review rejects the work, its specific comments go back to the writer for a new attempt and another independent review. Every completed review and its checks are saved durably, including across interruptions. Work that reaches the round limit without approval is left for the owner to handle and is not presented as ready to submit.

When the writer identifies missing input that only the owner can provide, such as an original recording, measured data, or capture conditions, the workflow completes one independent review and pauses as `needs_student`. The `status` command lists what is missing. After the owner supplies the material and requests a revision, the writer receives the latest rejected review; the reviewer still sees only the assignment and current deliverables. Repairable code and analysis issues continue through the normal revision loop.

For an assignment the owner does not need to submit, run `avatarthu ignore TASK_ID --reason "No resubmission needed"`. Ignored assignments stop processing and refreshing notifications, and later material updates do not queue them again. Historical artifacts, reviews, and card records remain intact. Wait for any active processing to finish before ignoring a task; submitted tasks and tasks with a pending submission result cannot be ignored.

The workspace assignment page also has an **Ignore assignment** action with an optional reason. Course assignment lists hide ignored tasks by default; select **Ignored** to find them and choose **Restore assignment**, or run `avatarthu restore TASK_ID`. Restoration returns to the previous status, or queues a new check if the materials changed while ignored. Historical artifacts and card receipts remain intact.

Review distinguishes defects in the deliverables from execution-environment limits. A sandbox that cannot open a graphical window is recorded as a limitation, not evidence that the program is broken. Review combines source inspection, independent calculations, and actual runtime screenshots; missing evidence for essential behavior can still prevent approval.

Writer and reviewer processes set `AVATARTHU_HEADLESS=1`. Background checks exercise algorithms and command-line paths without creating Tkinter or Cocoa windows. GUI event checks replace Tkinter modules before import and use stateful fake widgets; they do not count as real-window verification. Assignments should separate `--test` from GUI startup and refuse GUI startup under this environment variable. Existing genuine screenshots may be reused, with missing visual checks recorded honestly.

Cross-review can catch omissions and mistakes, but it does not guarantee mathematical, experimental, or program correctness. You remain responsible for the final review and submission decision.

## Feishu and review

```sh
avatarthu login lark
avatarthu notifications off
avatarthu notifications on
```

Feishu login reuses a valid local Lark CLI session. If none is configured, it guides you through application setup and authorization. If the CLI is missing, `login lark` can use an existing npm installation to install it into AvatarTHU's tools directory. A different Feishu account cannot take over confirmation rights for existing assignments.

1. Unread announcements are archived and sent to the owner. **A successful delivery receipt is saved before the announcement is marked read.** If marking fails, only that operation is retried, avoiding duplicate messages. Announcements remain unread when Feishu is disabled.
2. For pending assignments, the application downloads the description, attachments, and course materials. Writing and review happen inside that assignment's directory.
3. The conversation receives a review card. Each assignment keeps one cloud document and updates the same link for later revisions; all deliverables are embedded there and every independent review remains at the end. Documents have five sections: **assignment description, progress and key results, complete deliverables, review and actions, and independent review history**. They support numbered lists, formulas, tables, and result images. Native PDF and Office attachments preserve the original report layout for preview.
4. Leave document comments and choose “按文档批注修改” (“Revise from document comments”), write feedback on the card, reply to the current card, or run `avatarthu revise TASK_ID --feedback "Your requested changes"` locally.
5. Only the owner's submission action on the current revision's card can upload the work. The revision, message, nonce, and local file hashes must match. School-side requirements, attachments, and the deadline are checked again. A new revision invalidates the old card.
6. Submission status is persisted before contacting the school API. When a timeout or disconnection leaves the result unknown, **the upload is never retried automatically**. The owner must check Web Learning.
7. From revision 2 onward, a **Changes in this revision** section appears near the beginning: responses to feedback, unresolved items, links to the previous review and deliverables, and actual file changes. Text, code, and ZIP members support line comparisons; PDF and Office files remain available side by side. Responses are labeled as writer notes and are not passed to the independent reviewer. Missing or changed historical files are reported instead of inventing differences.

Local-only mode creates an HTML review page with the same sections. Run `avatarthu status` to find its path, and submit manually through the school website. Enabling Feishu later can publish an existing revision as a document and card without redoing the assignment.
## Desktop workspace

Run `avatarthu app` or click the menu bar seal. The App connects internally to the Go backend and preserves the existing local course and file storage.

- **Assignment review** opens first. The inbox lists assignments waiting for you and work in progress. Switch filters to see published deliveries or all assignments.
- Open a running assignment to follow its **workflow**. The view shows the active writer or reviewer, round, observed tool activity, deliverables, and completed review decisions. Published assignments open in **对照审阅** with the original prompt and the answer preview side by side. Select a shared question number to align both documents. For scans or differently numbered answers, use **标记对应位置** to save a pair of reading positions. File selection, pages, and zoom are remembered for each published revision.
- Each assignment has one conversation with its writer. The conversation opens in **问主写** mode for questions about the approach, progress, or a specific frozen file. A separate read-only session can answer while production continues. Choose **调整产物** to request changes, attach file references, or quote an independent review comment.
- Instructions sent during work are saved and handed to the writer at a stage boundary. The writer continues from the latest candidate and replies with the changes, then an independent reviewer checks the result. A change after a delivery is frozen goes into a new revision. Messages retain their status and revision when the assignment is reopened. Use the report editor for direct text edits.
- **Courses** and **Course files** provide course materials, announcements, uploads and directory navigation. Preview PDFs, images, text, HTML and ZIP files, including source files inside ZIPs. Uploaded materials support renaming and recoverable removal.
- **Settings and status** contains writer and reviewer selection, course polling and connection checks. Uploading to school requires the owner's decision on the current Feishu card. In local-only mode the owner submits on the school website.

The App starts the installed backend and reconnects after restarts. Existing local bookmarks remain compatible, but normal access is through the App or menu bar. Feishu remains the cross-device entry point.


## Edit a report and hand off the final manuscript

Run `avatarthu edit` (or `avatarthu edit TASK_ID`), or open the editor from an assignment in the App. The editor and workspace share one window. The Go backend handles draft storage and Agent actions, preserving the existing writer, reviewer and submission rules.

The editor reconnects when the backend returns. Existing local editor links and drafts remain compatible; normal use requires no copied address or access token. If another program occupies the backend port, the App reports the connection problem while course polling and keepalive continue independently.

1. **Edit directly.** Click a paragraph in the HTML preview and edit its text in the side panel. Changes save automatically. The Markdown tab supports precise source edits, and Changes shows the original alongside your draft. Download the Markdown alone or with its screenshots.
2. **Ask for a scoped rewrite.** Select one paragraph or choose **多选** to pick several, including nonadjacent paragraphs. Shift selects a range; ⌘ / Ctrl toggles paragraphs; dragging across text selects the touched paragraphs. The side panel lists the full selection. One instruction sends them together to the configured writer in a fresh CLI session with its default model. Adjacent paragraphs can be rewritten together; separate passages receive separate before/after suggestions, preserving unselected content. For precise selections, use the paragraph field or Markdown tab. Choose **采用全部修改** to apply all proposed replacements or keep the original. If a selected passage has changed meanwhile, the editor preserves your draft and asks you to select again.
3. **Hand off the manuscript.** “交给主写更新产物” hands a snapshot of your draft and images to the writer. It preserves your wording while updating the PDF, HTML, report source bundle, report inside code archives, and other affected files. The normal independent review follows, with failed reviews returning to the writer. Progress appears on the page and the existing Feishu document is updated.
4. **Review the new version.** When processing finishes, load the new manuscript and inspect the updated artifacts. Loading a new version backs up the old draft; edits made after handoff stay separate from the submitted snapshot. School submission still requires your decision on the latest Feishu card.

Choose **预览 HTML** to open a standalone reading page, or **下载 HTML** to download one self-contained file with the text, layout, and screenshots. It works offline. Use `avatarthu edit --export-html TASK_ID` to export the current draft from the CLI. New `report.md` deliverables automatically generate `report.html` before independent review and publication.

Drafts, images, request receipts, and backups live in the assignment's `workspace/editor/` directory. Previously frozen deliverables and card receipts stay intact. Requests share the writer/reviewer worker. Interrupted scoped rewrites resume in fresh sessions after a daemon restart, preserving each attempt's logs. The writer suggestions panel shows request progress, proposals and retries. Each scoped attempt has a 10-minute timeout, or the configured stage timeout if shorter. Network errors and timeouts requeue after one minute, stopping after three consecutive failures. Login and quota problems show an actionable error immediately. Use **重新尝试** or `avatarthu retry --tool codex` / `claude` to recover. Scoped edits can inspect current deliverables; if code changes are needed, the suggestion explains them so they can be carried out through the final-manuscript handoff. Conflicting saves from another tab are rejected without overwriting that tab's text; download your unsaved text before refreshing.

New reports include `report.md` and `report-source.zip` (Markdown plus relative image paths), so editable sources are published with each revision in the same review document. For older reports that have no source, paste Markdown into the editor. The editor listens only on the local computer; Feishu remains the remote review and notification entry point.

Submission packages use one archive layer. The writer explicitly selects the minimal required files through `submission_files`; editing and presentation downloads remain separate. Each assignment root contains only `submission/`, `submission.zip`, `workspace/`, and `presentation/`. All new file and intermediate directory names use English ASCII characters.

`avatarthu files TASK_ID` verifies and prints the top-level submission folder. `avatarthu export TASK_ID` returns its matching ZIP. Modified copies are preserved rather than overwritten. Explicit artifact exports go under `workspace/exports/rN/`. Neither command uploads homework or changes existing cards.

## Execution errors and recovery

The App settings and `avatarthu status` show the connection state for card callbacks and messages. When the Feishu WebSocket disconnects, both show that they are reconnecting. The backend checks Feishu’s online connection count and re-establishes a persistently offline connection. To reconnect manually, choose “重连飞书” in settings or run `avatarthu reconnect lark`. If a card reports that the callback is offline, check the assignment after reconnection. Click the current card again only if the assignment is still awaiting approval. For an unknown submission result, check the receipt in Web Learning.

When a listener process exits, its status includes the reason, consecutive failures, and next retry time. Connection conflicts, authorization, permission, and CLI version errors retry every 15 minutes. Temporary failures back off from 1 to 15 minutes.

If another program or device already listens on the same Feishu app, stop that listener or select a Lark CLI profile for a different app:

```sh
lark-cli profile list
avatarthu login lark --profile my-avatar
```

Use an existing profile name; app secrets stay in Lark CLI's credential storage. AvatarTHU pins the selected profile and its authenticated owner without changing the global CLI default. After switching apps, `avatarthu resend TASK_ID` sends the current review card with the latest review document. The previous card can no longer submit that version, and its receipt is preserved. Retrying a failed resend reuses the pending send request to avoid duplicate messages.

The daemon writes a local heartbeat every 15 seconds. A heartbeat older than 90 seconds or an overdue scheduler stage produces an alert. Model stages use their configured timeout so normal long writing or review runs are not mistaken for a stalled scheduler. Alerts do not automatically restart the daemon or retry homework submissions. School keepalive remains every 10 minutes in the same Go process.

Authentication, quota/rate limits, incompatible CLI versions, permissions, and default configuration errors pause automatic retries for the affected tool. Temporary network errors and timeouts retry after 15 minutes. After fixing the account or environment, choose “恢复 Codex 任务” or “恢复 Claude 任务” in App settings, or run:

```sh
avatarthu retry --tool claude
avatarthu retry --tool codex
```

Recovery queues failed writing/review work and resumes from completed stages using that version's saved pairing. It never uploads homework or retries submissions with unknown outcomes. School keepalive, announcement synchronization, and Feishu callbacks continue running.

## Storage layout

The common entry point is `~/.avatarthu`, or `%USERPROFILE%\.avatarthu` on Windows. New macOS installations store data in `~/.local/share/avatarthu` and use `~/.avatarthu` as a symbolic link. Existing legacy data roots remain supported without forced migration; `courses/` may also point to a legacy `data/courses/` directory. See the [directory conventions](docs/directory-layout.md) for the full rules (in Chinese).

```text
~/.avatarthu/
├── bin/avatarthu                  # Native executable
├── apps/AvatarTHU.app             # Electron desktop workspace and menu bar
├── config.json                   # Roles, polling interval, CLI paths
├── session.json                  # Owner's Web Learning session
├── browser-profile/              # Dedicated browser login profile
├── courses/
│   └── semester/course-id/
│       ├── course.json
│       ├── notices/              # Original announcements and metadata
│       ├── courseware/           # Incrementally downloaded materials
│       └── homework/assignment-id/
│           ├── submission/       # Files to submit
│           ├── submission.zip    # Matching single-layer ZIP
│           ├── workspace/        # Inputs, runs, drafts, experiments, state
│           └── presentation/     # Display artifacts, frozen versions, reviews
├── data/                         # Task index, schedule, delivery receipts
├── logs/                         # Background and execution error logs
└── tools/                        # Optional Lark CLI installation
```

Legacy paths, file bytes and receipts remain compatible. Reorganization moves old execution state under `workspace/legacy/` and display files under `presentation/`, with old locations retained as compatibility entries outside the new four-entry root. See [directory conventions](docs/directory-layout.md). Runtime and course data stay outside Git.

## Common commands

```sh
avatarthu run                     # Scan and process now
avatarthu run --sync-only         # Only sync, download, and deliver announcements
avatarthu run --task TASK_ID      # Sync, then process only the specified assignment
avatarthu keepalive run           # Keep alive now and attempt session recovery
avatarthu app                     # Open the desktop workspace
avatarthu edit                    # Edit reports and hand off a final manuscript
avatarthu files TASK_ID           # Verify frozen files and submission contents; show paths
avatarthu export TASK_ID          # Print the current submission.zip path
avatarthu status                  # Services, authentication, tasks, and review links
avatarthu service stop            # Stop the background service; preserve data
avatarthu menubar status          # macOS menu bar status
avatarthu uninstall               # Disable the daemon and monitor; preserve data
```

## Development and distribution

Developer desktop builds require Node.js 22.12+ in addition to Go. Run `npm ci --prefix desktop`, `npm test --prefix desktop`, and `npm run test:app --prefix desktop`. `go run ./cmd/release` builds the complete distribution; `--cli-only` builds just the Go executable. The legacy Swift monitor source is retained for historical reference and is not included in new releases.


Developers use Go 1.27.1 and Node.js 22.12+. The backend is built with `CGO_ENABLED=0`. Complete releases include the Electron App, Go backend, and third-party licenses; end users do not need developer tools.

```sh
go test ./...
go vet ./...
CGO_ENABLED=0 go build -trimpath -o build/avatarthu ./cmd/avatarthu
go run ./cmd/release --os windows --arch amd64 --out dist
```

CI checks core workflows and fresh installation on macOS, Windows, and Linux. Releases include macOS arm64 / amd64, Windows amd64 / arm64, and Linux amd64 / arm64 builds, along with `SHA256SUMS` and third-party licenses.

This is an **Alpha** release for users willing to review their own work and report issues. School-side changes, different course materials, and browser authentication across platforms still need continued validation across accounts. The repository and releases are public; feedback and issues are welcome.

The Web Learning integration and macOS session import were adapted from AutoThu and our login/keepalive contributions, and are built into this project. See [THIRD_PARTY.md](THIRD_PARTY.md) for provenance and licenses.
