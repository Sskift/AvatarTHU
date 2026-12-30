package app

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type workspaceCourse struct{ ID, Name, Semester, Dir string }

func workspaceCourseID(dir string, semester, courseID any) string {
	// Renaming a legacy course must not invalidate existing workspace links.
	identity := strDefault(readMap(filepath.Join(dir, ".course-layout.json")), "identity_dir", dir)
	return fingerprint([]any{semester, courseID, identity})[:16]
}

func (a *App) workspaceCourses() []workspaceCourse {
	result := []workspaceCourse{}
	seen := map[string]bool{}
	for _, root := range []string{filepath.Join(a.Root, "courses"), a.data("courses")} {
		paths, _ := filepath.Glob(filepath.Join(root, "*", "*", "course.json"))
		for _, p := range paths {
			dir, err := filepath.EvalSymlinks(filepath.Dir(p))
			if err != nil || seen[dir] {
				continue
			}
			seen[dir] = true
			m := readMap(p)
			name := strDefault(m, "kcm", filepath.Base(dir))
			semester := strDefault(m, "xnxq", filepath.Base(filepath.Dir(dir)))
			result = append(result, workspaceCourse{workspaceCourseID(dir, semester, str(m, "wlkcid")), name, semester, dir})
		}
	}
	for _, st := range a.tasks() {
		ware := str(st, "courseware")
		if ware == "" {
			continue
		}
		dir := filepath.Dir(ware)
		if canonical, err := filepath.EvalSymlinks(dir); err == nil {
			dir = canonical
		}
		if seen[dir] {
			continue
		}
		seen[dir] = true
		result = append(result, workspaceCourse{workspaceCourseID(dir, st["semester"], st["course_id"]), str(st, "course"), str(st, "semester"), dir})
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Semester != result[j].Semester {
			return result[i].Semester > result[j].Semester
		}
		return result[i].Name < result[j].Name
	})
	return result
}
func (a *App) workspaceCourse(id string) workspaceCourse {
	for _, c := range a.workspaceCourses() {
		if c.ID == id {
			return c
		}
	}
	panic(fmt.Errorf("找不到这门课程"))
}
func courseContainsTask(c workspaceCourse, st M) bool {
	dir := filepath.Dir(str(st, "courseware"))
	if canonical, e := filepath.EvalSymlinks(dir); e == nil {
		dir = canonical
	}
	return dir == c.Dir
}
func publicCourseFile(rel string) string {
	if strings.ContainsAny(rel, "\\:") || filepath.IsAbs(rel) {
		return ""
	}
	p := strings.Split(filepath.ToSlash(rel), "/")
	for _, part := range p {
		if part == "" || strings.HasPrefix(part, ".") {
			return ""
		}
	}
	if len(p) >= 2 && p[0] == "courseware" && p[len(p)-1] != "index.json" {
		return "courseware"
	}
	if len(p) == 2 && p[0] == "notices" && strings.HasSuffix(p[1], ".md") {
		return "notice"
	}
	if len(p) >= 4 && p[0] == "homework" {
		if len(p) >= 5 && ((p[2] == "workspace" && p[3] == "source") || (p[2] == "presentation" && (p[3] == "outputs" || p[3] == "report-source"))) {
			p = append(append([]string{}, p[:2]...), p[3:]...)
		}
		switch p[2] {
		case "submission":
			return "submission"
		case "source":
			return "assignment"
		case "report-source":
			return "source"
		case "outputs":
			if len(p) == 5 && p[4] == "submission.zip" {
				return "submission"
			}
			if p[len(p)-1] != "review.md" && p[len(p)-1] != "submission.zip" {
				return "artifact"
			}
		}
	}
	if len(p) == 3 && p[0] == "homework" && p[2] == "submission.zip" {
		return "submission"
	}
	return ""
}
func (a *App) workspaceFiles(c workspaceCourse) []M {
	rows := []M{}
	roots := []string{filepath.Join(c.Dir, "courseware"), filepath.Join(c.Dir, "notices")}
	for _, kind := range []string{"source", "outputs", "report-source"} {
		paths, _ := filepath.Glob(filepath.Join(c.Dir, "homework", "*", kind))
		roots = append(roots, paths...)
		area := "presentation"
		if kind == "source" {
			area = "workspace"
		}
		paths, _ = filepath.Glob(filepath.Join(c.Dir, "homework", "*", area, kind))
		roots = append(roots, paths...)
	}
	seen := map[string]bool{}
	for _, root := range roots {
		canonical, err := filepath.EvalSymlinks(root)
		if err != nil || seen[canonical] {
			continue
		}
		seen[canonical] = true
		root = canonical
		for _, file := range visibleFiles(root) {
			rel := filepath.ToSlash(relative(c.Dir, file))
			parts := strings.Split(rel, "/")
			if len(parts) > 3 && parts[2] == "presentation" {
				parts = append(append([]string{}, parts[:2]...), parts[3:]...)
			}
			// Index downloads once; the submission copy remains directly accessible.
			if len(parts) >= 6 && parts[0] == "homework" && parts[2] == "outputs" && parts[4] == "submission" {
				continue
			}
			kind := publicCourseFile(rel)
			if kind == "" || kind == "submission" {
				continue
			}
			info, e := os.Stat(file)
			if e != nil {
				continue
			}
			title := filepath.Base(file)
			if kind == "notice" {
				var meta M
				if data, e := os.ReadFile(strings.TrimSuffix(file, ".md") + ".json"); e == nil && json.Unmarshal(data, &meta) == nil {
					title = strDefault(meta, "title", title)
				}
			}
			rows = append(rows, M{"title": title, "course_id": c.ID, "course": c.Name, "semester": c.Semester, "path": rel, "name": filepath.Base(file), "kind": kind, "size": info.Size(), "modified_at": info.ModTime().UTC().Format(time.RFC3339), "editable": strings.HasPrefix(rel, "courseware/user/")})
		}
	}
	sort.Slice(rows, func(i, j int) bool { return str(rows[i], "modified_at") > str(rows[j], "modified_at") })
	return rows
}
func (a *App) workspaceHealth() M {
	h := readMap(a.data("daemon-health.json"))
	keep := readMap(filepath.Join(filepath.Dir(a.session()), "keepalive-status.json"))
	cfg := a.config()
	now := time.Now()
	if str(keep, "state") == "valid" && !workspaceFresh(str(keep, "last_success"), now, 15*time.Minute) {
		keep["state"] = "stale"
		keep["message"] = "保活记录待更新"
	}
	writer, reviewer := configuredHarnesses(cfg)
	cli := []M{}
	var checks []M
	if e := attempt(func() {
		if exists(a.data("cli-health.json")) {
			check(json.Unmarshal(readBytes(a.data("cli-health.json")), &checks))
		}
	}); e != nil {
		checks = nil
	}
	for _, tool := range []string{"claude", "codex"} {
		entry := M{"tool": tool, "required": tool == writer || tool == reviewer, "state": "unknown", "reason": "尚未检查"}
		for _, check := range checks {
			if str(check, "tool") == tool {
				entry["state"] = "unavailable"
				if boolean(check, "usable") {
					entry["state"] = "ready"
				}
				entry["reason"] = strings.TrimSpace(str(check, "reason") + " " + str(check, "action"))
				if !workspaceFresh(str(check, "checked_at"), now, 10*time.Minute) {
					entry["state"] = "stale"
					entry["reason"] = "检查记录待更新"
				}
			}
		}
		execution := readMap(a.data(tool + "-execution.json"))
		if str(execution, "state") == "failed" || str(execution, "state") == "running" {
			entry["state"] = execution["state"]
			entry["reason"] = strings.TrimSpace(strDefault(execution, "reason", str(execution, "phase")) + " " + str(execution, "action"))
		}
		cli = append(cli, entry)
	}
	return M{"daemon": M{"state": h["state"], "phase": h["phase"], "time": h["time"], "problem": daemonProblem(h, time.Now())}, "learn": M{"state": keep["state"], "message": keep["message"], "last_success": keep["last_success"]}, "lark": M{"enabled": a.enabled(), "actions": readMap(a.data("actions-health.json"))["state"], "messages": readMap(a.data("messages-health.json"))["state"]}, "cli": cli, "writer": writer, "reviewer": reviewer, "poll_hours": float64(number(cfg, "poll_interval_seconds", 43200)) / 3600, "next_scan": a.nextScan(readMap(a.data("schedule.json"))).Format(time.RFC3339), "scan": readMap(a.data("workspace-scan.json")), "version": Version}
}
func (a *App) workspaceOverview() M {
	courses, tasks := []M{}, []M{}
	allTasks := a.tasks()
	for _, c := range a.workspaceCourses() {
		count := 0
		for _, st := range allTasks {
			if courseContainsTask(c, st) {
				count++
				item := editorTaskSummary(st)
				artifactCount := len(objects(st["artifacts"]))
				hasDelivery := artifactCount > 0 && !boolean(st, "artifacts_removed")
				if !hasDelivery {
					for _, old := range objects(st["revision_history"]) {
						if !boolean(old, "artifacts_removed") && len(objects(old["artifacts"])) > 0 {
							hasDelivery = true
							break
						}
					}
				}
				merge(item, M{"course_id": c.ID, "semester": c.Semester, "deadline": st["deadline"], "updated_at": st["updated_at"], "artifact_count": artifactCount, "has_delivery": hasDelivery})
				tasks = append(tasks, item)
			}
		}
		courses = append(courses, M{"id": c.ID, "name": c.Name, "semester": c.Semester, "tasks": count})
	}
	return M{"courses": courses, "tasks": tasks, "health": a.workspaceHealth()}
}
func workspaceReview(entry M) M {
	row := M{}
	for _, key := range []string{"id", "revision", "round", "approved", "summary", "comments", "checks", "limitations", "reviewed_at", "reviewer", "writer", "packaging_error", "owner_message_ids"} {
		row[key] = entry[key]
	}
	return row
}

func (a *App) hasReportSource(st M) bool {
	original, bundle, file := editorSources(st)
	if original != "" || bundle != "" || file != "" {
		return true
	}
	draft := readMap(filepath.Join(a.editorDir(st), "draft.json"))
	return number(draft, "base_revision", 0) == publishedRevision(st) && str(draft, "markdown") != ""
}

// Use the frozen output for this revision. The top-level working copy may
// have been edited or exported manually since publication.
func workspaceDeliveryFile(c workspaceCourse, p string, revision int) M {
	canonical, err := filepath.EvalSymlinks(p)
	if err != nil {
		return nil
	}
	rel, err := filepath.Rel(c.Dir, canonical)
	if err != nil {
		return nil
	}
	rel = filepath.ToSlash(rel)
	kind := publicCourseFile(rel)
	if kind != "artifact" && kind != "submission" {
		return nil
	}
	info, err := os.Stat(canonical)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	return M{"course_id": c.ID, "path": rel, "name": filepath.Base(p), "size": info.Size(), "kind": kind, "revision": revision}
}

type workspaceRevisionRequest struct {
	Revision    int      `json:"revision"`
	Instruction string   `json:"instruction"`
	Files       []string `json:"files"`
}

func (a *App) workspaceRevise(id string, in workspaceRevisionRequest) {
	path := a.taskPath(id)
	defer a.lock(id, false)()
	st := readMap(path)
	ensure(editorEditable(st), "当前状态不能接收修改，请查看最新进度")
	ensure(in.Revision == number(st, "revision", 1), "作业版本已更新，请重新审阅")
	instruction := strings.TrimSpace(in.Instruction)
	ensure(instruction != "" && len(instruction) <= 12000, "请填写修改意见（最多 12 KB）")
	available := map[string]bool{}
	if publishedRevision(st) == number(st, "revision", 1) {
		for _, artifact := range objects(st["artifacts"]) {
			available[filepath.Base(str(artifact, "path"))] = true
		}
	}
	for _, name := range in.Files {
		ensure(available[name], "所选文件不在本版交付中，请重新审阅")
		delete(available, name)
	}
	if len(in.Files) > 0 {
		instruction = "涉及文件：" + strings.Join(in.Files, "、") + "\n" + instruction
	}
	a.queueRevision(st, instruction)
}

func (a *App) workspaceTask(id string) M {
	st := readMap(a.taskPath(id))
	ensure(len(st) > 0, "找不到这份作业")
	result := editorTaskSummary(st)
	conversation := a.conversationView(st)
	result["conversation"] = conversation
	result["timeline"] = a.workspaceTimeline(st, conversation)
	merge(result, M{"description": st["description"], "deadline": st["deadline"], "summary": st["summary"], "updated_at": st["updated_at"], "reviews": []M{}, "revisions": []M{}})
	merge(result, M{"ignored_at": st["ignored_at"], "ignored_reason": st["ignored_reason"]})
	reviews := []M{}
	for _, r := range objects(st["review_history"]) {
		reviews = append(reviews, workspaceReview(r))
	}
	result["reviews"] = reviews
	result["has_report_source"] = a.hasReportSource(st)
	result["can_revise"] = editorEditable(st)
	revision := number(st, "revision", 1)
	target := revision
	plan := obj(st, "execution_plan")
	if str(st, "status") == "revision_ready" {
		target++
		plan = nil
	}
	writer, reviewer := str(plan, "writer"), str(plan, "reviewer")
	if len(plan) == 0 {
		if target != revision || str(st, "status") == "queued" {
			writer, reviewer = configuredHarnesses(a.config())
		} else {
			for _, review := range reviews {
				if number(review, "revision", 0) == revision {
					writer, reviewer = str(review, "writer"), str(review, "reviewer")
				}
			}
		}
	}
	workflow := M{"writer": writer, "reviewer": reviewer, "target_revision": target, "feedback": st["feedback"]}
	if target == revision {
		workflow["round"] = st["review_round"]
	}
	if publishedRevision(st) == revision && target == revision {
		workflow["blockers"] = texts(st["blockers"])
		workflow["student_inputs"] = texts(st["student_inputs"])
	}
	result["workflow"] = workflow
	for _, c := range a.workspaceCourses() {
		if !courseContainsTask(c, st) {
			continue
		}
		result["course_id"] = c.ID
		attachments := []M{}
		if source, e := filepath.EvalSymlinks(str(st, "folder")); e == nil {
			for _, file := range visibleFiles(source) {
				rel, e := filepath.Rel(c.Dir, file)
				if e != nil {
					continue
				}
				rel = filepath.ToSlash(rel)
				if publicCourseFile(rel) != "assignment" {
					continue
				}
				info, e := os.Stat(file)
				if e == nil {
					attachments = append(attachments, M{"course_id": c.ID, "path": rel, "name": filepath.Base(file), "size": info.Size(), "kind": "assignment"})
				}
			}
		}
		result["attachments"] = attachments
		histories := append([]M{}, objects(st["revision_history"])...)
		histories = append(histories, st)
		revisions := []M{}
		seen := map[int]bool{}
		for i := len(histories) - 1; i >= 0; i-- {
			r := histories[i]
			if boolean(r, "artifacts_removed") {
				continue
			}
			n := publishedRevision(r)
			if seen[n] {
				continue
			}
			seen[n] = true
			files := []M{}
			for _, artifact := range objects(r["artifacts"]) {
				p := str(artifact, "path")
				if file := workspaceDeliveryFile(c, p, n); file != nil {
					file["source_path"] = str(artifact, "source_path")
					if selected, known := artifact["in_submission"].(bool); known {
						file["submission_member"] = selected
					}
					files = append(files, file)
				}
			}
			submission := workspaceDeliveryFile(c, str(r, "submission"), n)
			if submission != nil {
				submission["sha256"] = str(r, "sha256")
			}
			if len(files) > 0 || submission != nil {
				notes := r["revision_notes"]
				if p := obj(r, "presentation"); len(p) != 0 {
					notes = p["revision_notes"]
				}
				revisions = append(revisions, M{"revision": n, "files": files, "submission": submission, "revision_notes": notes})
			}
		}
		result["revisions"] = revisions
		break
	}
	return result
}
func (a *App) workspaceFile(c workspaceCourse, rel string) string {
	ensure(publicCourseFile(rel) != "", "此文件不在课程资料或交付产物中")
	p := c.Dir
	for _, part := range strings.Split(rel, "/") {
		p = filepath.Join(p, part)
		info, e := os.Lstat(p)
		check(e)
		ensure(info.Mode()&os.ModeSymlink == 0, "不允许符号链接文件")
	}
	info, e := os.Stat(p)
	check(e)
	ensure(info.Mode().IsRegular(), "只能访问普通文件")
	return p
}
func (a *App) workspaceUpload(w http.ResponseWriter, r *http.Request, c workspaceCourse) M {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<20)
	check(r.ParseMultipartForm(1 << 20))
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	f, header, e := r.FormFile("file")
	check(e)
	defer f.Close()
	name := englishName(filepath.Base(header.Filename))
	ensure(name != "" && name != "index.json" && !strings.HasPrefix(name, "."), "文件名无效")
	defer a.lock("workspace-"+c.ID, true)()
	dir := filepath.Join(c.Dir, "courseware", "user")
	workspaceUploadDir(c)
	dest := filepath.Join(dir, name)
	ensure(workspaceAbsent(dest), "已有同名文件，请先重命名")
	temp, e := os.CreateTemp(dir, ".upload-*")
	check(e)
	defer os.Remove(temp.Name())
	defer temp.Close()
	_, e = io.Copy(temp, f)
	check(e)
	check(temp.Close())
	check(replaceFile(temp.Name(), dest))
	return M{"name": name, "message": "已加入补充资料。下次扫描会检测材料更新。"}
}
func (a *App) workspaceFileAction(c workspaceCourse, in M) M {
	defer a.lock("workspace-"+c.ID, true)()
	rel := str(in, "path")
	ensure(strings.HasPrefix(rel, "courseware/user/"), "只能重命名或移除自己上传的补充资料")
	p := a.workspaceFile(c, rel)
	switch str(in, "action") {
	case "rename":
		name := strings.TrimSpace(str(in, "name"))
		ensure(name != "" && name == englishName(name) && filepath.Base(name) == name && !strings.ContainsAny(name, "/\\") && !strings.HasPrefix(name, "."), "请使用有效英文文件名")
		dest := filepath.Join(filepath.Dir(p), name)
		ensure(workspaceAbsent(dest), "已有同名文件")
		check(os.Rename(p, dest))
		return M{"message": "已重命名"}
	case "remove":
		dir := a.data("workspace-trash", randomID(12))
		mkdir(dir)
		writeJSON(filepath.Join(dir, "receipt.json"), M{"course_id": c.ID, "path": rel, "removed_at": stamp()})
		check(os.Rename(p, filepath.Join(dir, filepath.Base(p))))
		return M{"message": "已移入本机回收目录"}
	}
	panic(fmt.Errorf("无效文件操作"))
}
func (a *App) workspaceAPI(w http.ResponseWriter, r *http.Request) bool {
	if r.URL.Path != "/api/workspace" && !strings.HasPrefix(r.URL.Path, "/api/workspace/") {
		return false
	}
	var result any
	e := attempt(func() {
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		action := ""
		if len(parts) > 2 {
			action = parts[2]
		}
		switch {
		case r.Method == "GET" && action == "":
			result = a.workspaceOverview()
		case r.Method == "GET" && action == "health":
			result = a.workspaceHealth()
		case action == "graduation" && len(parts) == 3 && r.Method == "GET":
			result = a.graduationStatus()
		case action == "graduation" && len(parts) == 3 && r.Method == "POST":
			var in graduationInput
			check(decodeWorkspaceJSON(w, r, &in))
			result = a.saveGraduation(in)
		case action == "graduation" && len(parts) == 4 && parts[3] == "review" && r.Method == "POST":
			var in struct{ ID string }
			check(decodeWorkspaceJSON(w, r, &in))
			result = a.startGraduationReview(in.ID)
		case r.Method == "GET" && action == "files":
			rows := []M{}
			for _, c := range a.workspaceCourses() {
				if id := r.URL.Query().Get("course"); id == "" || id == c.ID {
					rows = append(rows, a.workspaceFiles(c)...)
				}
			}
			result = rows
		case r.Method == "GET" && action == "directory":
			result = a.workspaceDirectory(a.workspaceCourse(r.URL.Query().Get("course")), r.URL.Query().Get("path"))
		case r.Method == "GET" && action == "task" && len(parts) == 5 && (parts[4] == "submission-tree" || parts[4] == "file-change"):
			st := readMap(a.taskPath(parts[3]))
			n, err := strconv.Atoi(r.URL.Query().Get("revision"))
			ensure(len(st) != 0 && err == nil && n > 0 && reviewVersion(st, n) != nil, "找不到该版提交件")
			if parts[4] == "submission-tree" {
				result = a.workspaceSubmissionTree(st, n)
			} else {
				result = a.workspaceFileChange(st, n, r.URL.Query().Get("name"))
			}
		case r.Method == "GET" && action == "task" && len(parts) == 5 && parts[4] == "activity":
			st := readMap(a.taskPath(parts[3]))
			ensure(len(st) > 0, "找不到这份作业")
			conversation := a.conversationView(st)
			result = M{"id": parts[3], "revision": st["revision"], "status": st["status"], "updated_at": st["updated_at"],
				"timeline": a.workspaceTimeline(st, conversation), "conversation": conversation}
		case r.Method == "GET" && action == "task" && len(parts) == 4:
			result = a.workspaceTask(parts[3])
		case r.Method == "POST" && action == "task" && len(parts) == 5 && parts[4] == "file-edit":
			var in workspaceTextEdit
			check(decodeWorkspaceJSON(w, r, &in))
			a.acceptWorkspaceText(parts[3], in)
			result = a.workspaceTask(parts[3])
		case r.Method == "POST" && action == "task" && len(parts) == 5 && parts[4] == "conversation":
			var in conversationRequest
			check(decodeWorkspaceJSON(w, r, &in))
			a.sendConversation(parts[3], in)
			result = a.workspaceTask(parts[3])
		case r.Method == "POST" && action == "task" && len(parts) == 5 && parts[4] == "revise":
			var in workspaceRevisionRequest
			check(decodeWorkspaceJSON(w, r, &in))
			a.workspaceRevise(parts[3], in)
			result = a.workspaceTask(parts[3])
		case r.Method == "POST" && action == "task" && len(parts) == 5 && (parts[4] == "ignore" || parts[4] == "restore"):
			in := M{}
			check(decodeWorkspaceJSON(w, r, &in))
			if parts[4] == "ignore" {
				a.ignoreTask(parts[3], strDefault(in, "reason", "本人确认无需提交"))
			} else {
				a.restoreTask(parts[3])
			}
			result = a.workspaceTask(parts[3])
		case (action == "preview" || action == "file") && r.Method == "GET":
			c := a.workspaceCourse(r.URL.Query().Get("course"))
			if preview := a.workspaceReadFile(w, r, c, action == "preview"); preview != nil {
				result = preview
			}
		case action == "upload" && r.Method == "POST":
			result = a.workspaceUpload(w, r, a.workspaceCourse(r.URL.Query().Get("course")))
		case action == "file-action" && r.Method == "POST":
			in := M{}
			check(decodeWorkspaceJSON(w, r, &in))
			result = a.workspaceFileAction(a.workspaceCourse(str(in, "course")), in)
		case action == "settings" && r.Method == "POST":
			in := M{}
			check(decodeWorkspaceJSON(w, r, &in))
			writer, reviewer := str(in, "writer"), str(in, "reviewer")
			ensure(validHarness(writer) && validHarness(reviewer), "请选择 Claude 或 Codex")
			hours, ok := in["poll_hours"].(float64)
			ensure(ok && hours >= 1.0/60 && hours <= 8760, "课程扫描间隔应为 1 分钟至 365 天")
			a.configure([]string{"--writer", writer, "--reviewer", reviewer, "--poll-interval", strconv.FormatFloat(hours, 'f', -1, 64) + "h"})
			a.wakeEditor()
			a.wakeSync()
			result = a.workspaceHealth()
		case action == "scan" && r.Method == "POST":
			defer a.lock("workspace-scan", true)()
			m := readMap(a.data("workspace-scan.json"))
			if state := str(m, "state"); state != "queued" && state != "running" {
				m = M{"id": randomID(12), "state": "queued", "requested_at": stamp()}
				writeJSON(a.data("workspace-scan.json"), m)
			}
			a.wakeSync()
			result = m
		default:
			panic(fmt.Errorf("无效工作台请求"))
		}
	})
	if e != nil {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(409)
		writeWorkspaceJSON(w, M{"error": safeError(e)})
	} else if result != nil {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		writeWorkspaceJSON(w, result)
	}
	return true
}
func decodeWorkspaceJSON(w http.ResponseWriter, r *http.Request, in any) error {
	return json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(in)
}
func writeWorkspaceJSON(w http.ResponseWriter, value any) { _ = json.NewEncoder(w).Encode(value) }

func workspaceAbsent(path string) bool { _, err := os.Lstat(path); return os.IsNotExist(err) }
func workspaceUploadDir(c workspaceCourse) {
	p := c.Dir
	for _, part := range []string{"courseware", "user"} {
		p = filepath.Join(p, part)
		if e := os.Mkdir(p, 0700); e != nil && !os.IsExist(e) {
			check(e)
		}
		info, e := os.Lstat(p)
		check(e)
		ensure(info.IsDir() && info.Mode()&os.ModeSymlink == 0, "补充资料目录不能使用符号链接")
	}
}

func workspaceFresh(value string, now time.Time, maxAge time.Duration) bool {
	at := parseTime(value)
	return !at.IsZero() && now.Sub(at) < maxAge && now.Sub(at) >= -time.Minute
}
