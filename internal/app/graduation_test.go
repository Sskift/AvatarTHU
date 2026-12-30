package app

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Synthetic data only. An outside elective, cross-listed course, repeated
// transcript entry and an unconfirmed registration must not inflate the total.
func graduationFixture() graduationInput {
	book := graduationCourse{"71000001", "甲课", 2, "passed"}
	lang := graduationCourse{"71000002", "乙课", 2, "exempt"}
	exam := graduationCourse{"71000003", "丙测试", 0, "passed"}
	now := graduationCourse{"71000004", "丁课", 3, "selected"}
	thesis := graduationCourse{"71000005", "综合论文训练", 8, "selected"}
	stale := graduationCourse{"71000006", "下学期课", 4, "selected"}
	outside := graduationCourse{"71000007", "方案外课", 5, "passed"}
	in := graduationInput{Year: "2024", Major: "测试专业", School: "测试学院", Required: 15, Recorded: 2,
		Term: "2027-2028秋季学期", PlanID: "121", HandbookID: "H-1", RelationID: "R-1", PolicyID: "P-1",
		Passed: []graduationCourse{book, book, lang, exam, outside}, Current: []string{now.Code, thesis.Code},
		Groups: []graduationGroup{
			{Name: "基础", Required: 3, Recorded: 2, Count: 1, Completed: 1, Courses: []graduationCourse{book, now, stale}},
			{Name: "方向", Required: 2, Count: 1},
			{Name: "语言", Required: 2, Courses: []graduationCourse{{lang.Code, lang.Name, 2, "missing"}}},
			{Name: "测试", Count: 1, Completed: 1, Met: true, Courses: []graduationCourse{exam}},
			{Name: "交叉", Required: 2, Recorded: 2, Completed: 1, Met: true, Courses: []graduationCourse{book}},
			{Name: "论文", Required: 8, Courses: []graduationCourse{thesis}},
			{Name: "交叉", Required: 2, Recorded: 2, Count: 2, Completed: 1, Courses: []graduationCourse{book}},
		},
		Catalog:   map[string][]string{"方向": {"72000001", "72000002"}},
		Relations: []graduationRelation{{book.Code, "72000001", book.Name, 2, 4}, {"72000002", outside.Code, outside.Name, 5, 3}},
	}
	return in
}

func TestGraduationStagesAndTransfer(t *testing.T) {
	in := graduationFixture()
	got := in.audit()
	if got["recorded"] != 2.0 || got["earned"] != 4.0 || got["end"] != 7.0 || got["final"] != 15.0 || len(objects(got["courses"])) != 6 {
		t.Fatal(got)
	}
	groups := objects(got["groups"])
	if str(groups[0], "status") != "本学期通过后达标" || string(jsonBytes(groups[0]["critical"])) != `["丁课"]` {
		t.Fatal("failed to identify critical enrolment", groups[0])
	}
	want := []string{"本学期通过后达标", "替代待认定", "待同步", "已达标", "已达标", "论文通过后达标", "缺口"}
	if len(groups) != len(want) {
		t.Fatal(groups)
	}
	for i, g := range groups {
		if g["status"] != want[i] {
			t.Fatal(i, g)
		}
	}
	if !strings.Contains(string(jsonBytes(groups[2])), "免修") || !strings.Contains(string(jsonBytes(got["warnings"])), "下学期课") {
		t.Fatal(got)
	}
	alts := objects(got["alternatives"])
	if len(alts) != 1 || alts[0]["to"] != "72000001" || !boolean(alts[0], "in_plan") || !boolean(alts[0], "covers") {
		t.Fatal(alts)
	}
	impact := objects(alts[0]["impacts"])
	if len(impact) != 3 || !boolean(impact[0], "met") || impact[0]["remaining"] != 3.0 || boolean(impact[1], "met") {
		t.Fatal(impact)
	}
	in.RelationID = "../bad"
	in.Current = nil
	in.Groups[0].Recorded = 1
	got = in.audit()
	if len(objects(got["alternatives"])) != 0 || got["final"] != 4.0 || objects(got["groups"])[0]["status"] != "数据待核" || strings.Contains(string(jsonBytes(got)), "../bad") {
		t.Fatal(got)
	}
}

func TestGraduationAPIAndAgents(t *testing.T) {
	a := testApp(t)
	a.saveConfig(M{"writer_harness": "codex", "reviewer_harness": "codex", "max_review_rounds": 2})
	const path = "/api/workspace/graduation"
	if len(editorResult(t, editorCall(t, a, path, nil))) != 0 {
		t.Fatal("unexpected report")
	}
	data := parseMap(jsonBytes(graduationFixture()))
	data["raw"] = "unrelated private marker"
	initial := editorResult(t, editorCall(t, a, path, data))
	id := str(initial, "id")
	if id == "" || strings.Contains(string(jsonBytes(initial)), "private marker") {
		t.Fatal(initial)
	}
	if editorCall(t, a, path, M{}).Code == 200 || editorCall(t, a, path+"/review", M{"id": "old"}).Code == 200 {
		t.Fatal("accepted invalid snapshot")
	}
	if a.graduationStatus()["id"] != id {
		t.Fatal("lost snapshot after invalid refresh")
	}
	started, resume := make(chan bool, 1), make(chan bool)
	a.RunModel = func(engine, job, prompt string, schema M, role string, plan M) M {
		if engine != "codex" || !boolean(plan, "read_only") || !strings.Contains(prompt, "72000001") || strings.Contains(prompt, "private marker") {
			t.Error("wrong agent input")
		}
		switch filepath.Base(job) {
		case "01-writer":
			started <- true
			<-resume
			return M{"answer": "first-draft", "scratch": "writer-only"}
		case "01-reviewer":
			if role != "graduation-reviewer" || !strings.Contains(prompt, "first-draft") || strings.Contains(prompt, "writer-only") {
				t.Error("bad reviewer input")
			}
			return M{"approved": false, "comments": "feedback-marker"}
		case "02-writer":
			if !strings.Contains(prompt, "feedback-marker") || !strings.Contains(prompt, "first-draft") {
				t.Error("revision missing")
			}
			return M{"answer": "new-draft"}
		case "02-reviewer":
			if strings.Contains(prompt, "feedback-marker") || strings.Contains(prompt, "first-draft") || !strings.Contains(prompt, "new-draft") {
				t.Error("leaked previous context")
			}
			return M{"approved": true, "comments": "ok"}
		}
		panic("unexpected stage")
	}
	editorResult(t, editorCall(t, a, path+"/review", M{"id": id}))
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("writer did not start")
	}
	if editorCall(t, a, path, data).Code == 200 || editorCall(t, a, path+"/review", M{"id": id}).Code == 200 || a.graduationStatus()["state"] != "writing" {
		t.Error("active review not protected")
	}
	close(resume)
	done := waitGraduation(t, a)
	if done["state"] != "approved" || done["answer"] != "new-draft" || len(objects(done["reviews"])) != 2 {
		t.Fatal(done)
	}
	for _, dir := range []string{"01-writer", "01-reviewer", "02-writer", "02-reviewer"} {
		if len(readMap(a.data("graduation", id, str(done, "run"), dir, "result.json"))) == 0 {
			t.Fatal("missing stage", dir)
		}
	}
}

func waitGraduation(t *testing.T, a *App) M {
	t.Helper()
	end := time.Now().Add(5 * time.Second)
	for time.Now().Before(end) {
		if unlock, ok := a.tryLock("graduation"); ok {
			unlock()
			return a.graduationStatus()
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out")
	return nil
}

func TestGraduationInterruptedRejectedAndFailed(t *testing.T) {
	a := testApp(t)
	a.saveConfig(M{"writer_harness": "claude", "reviewer_harness": "codex", "max_review_rounds": 1})
	start := a.saveGraduation(graduationFixture())
	id := str(start, "id")
	writeJSON(a.data("graduation", "latest.json"), M{"id": id, "state": "reviewing"})
	if a.graduationStatus()["state"] != "interrupted" {
		t.Fatal("interruption not detected")
	}
	a.RunModel = func(engine, job, prompt string, schema M, role string, plan M) M {
		if engine == "claude" {
			return M{"answer": "unapproved"}
		}
		return M{"approved": false, "comments": "revise"}
	}
	a.startGraduationReview(id)
	done := waitGraduation(t, a)
	if done["state"] != "rejected" || done["answer"] != nil || len(objects(done["reviews"])) != 1 {
		t.Fatal(done)
	}
	a.RunModel = func(string, string, string, M, string, M) M { panic("private failure") }
	a.startGraduationReview(id)
	done = waitGraduation(t, a)
	if done["state"] != "failed" || len(obj(done, "audit")) == 0 || strings.Contains(string(jsonBytes(done)), "private failure") {
		t.Fatal(done)
	}
}
