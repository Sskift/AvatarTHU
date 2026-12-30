//go:build !windows

package app

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestGraduationCLIProcesses(t *testing.T) {
	a := testApp(t)
	tmp := t.TempDir()
	writer := filepath.Join(tmp, "fake-claude")
	reviewer := filepath.Join(tmp, "fake-codex")
	writeFile(writer, []byte(`#!/bin/sh
set -e
case "$*" in *Read,Glob,Grep*);; *) exit 15;; esac
case "$*" in *--model*) exit 16;; esac
grep -q '72000001'
echo '{"type":"result","subtype":"success","structured_output":{"answer":"fixture-draft"}}'
`), 0700)
	writeFile(reviewer, []byte(`#!/bin/sh
set -e
case "$*" in *--ephemeral*read-only*);; *) exit 17;; esac
case "$*" in *--model*) exit 18;; esac
grep -q 'fixture-draft'
echo '{"approved":true,"comments":"fixture-ok"}' > engine-output.json
echo '{"type":"turn.completed"}'
`), 0700)
	a.saveConfig(M{"writer_harness": "claude", "reviewer_harness": "codex", "claude_cli": writer, "codex_cli": reviewer, "stage_timeout": 5})
	plan := a.pairing()
	if str(plan, "claude_cli") != writer || str(plan, "codex_cli") != reviewer {
		t.Fatal("disallowed test executor")
	}
	state := a.saveGraduation(graduationFixture())
	id := str(state, "id")
	a.startGraduationReview(id)
	done := waitGraduation(t, a)
	if done["state"] != "approved" || done["answer"] != "fixture-draft" {
		t.Fatal(done["state"])
	}
	run := str(done, "run")
	for _, role := range []string{"writer", "reviewer"} {
		p := a.data("graduation", id, run, "01-"+role)
		x := readMap(filepath.Join(p, "execution.json"))
		if str(x, "model_selection") != "cli-default" || !boolean(x, "fresh_session") || !strings.Contains(str(x, "role"), role) {
			t.Fatal(x)
		}
	}
	if len(readMap(a.data("codex-execution.json"))) != 0 || len(readMap(a.data("claude-execution.json"))) != 0 {
		t.Fatal("altered assignment state")
	}
}
