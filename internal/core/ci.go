package core

import (
	"encoding/json"
	"fmt"
	"strings"
)

const KindRunCI ApprovalKind = "run_ci"

const (
	CIWordRerunFailed = "rerun_failed"
	CIWordRerunAll    = "rerun_all"
	CIWordRerunJob    = "rerun_job"
	CIWordCancel      = "cancel"
	CIWordRunWorkflow = "run_workflow"
)

const (
	CIParamRuns      = "runs"
	CIParamJob       = "job"
	CIParamWorkflow  = "workflow"
	CIParamRef       = "ref"
	CIParamInputs    = "inputs"
	CIParamRunBranch = "run_branch"
	CIParamRunHeads  = "run_heads"
	CIParamRunPRs    = "run_prs"
)

type CIActionKind string

const (
	CIRerunFailed CIActionKind = CIWordRerunFailed
	CIRerunAll    CIActionKind = CIWordRerunAll
	CIRerunJob    CIActionKind = CIWordRerunJob
	CICancel      CIActionKind = CIWordCancel
	CIRunWorkflow CIActionKind = CIWordRunWorkflow
)

type CIAction struct {
	WorktreeID ID
	Repo       string
	Kind       CIActionKind
	Runs       []int64
	Job        int64
	Workflow   string
	Ref        string
	Inputs     map[string]string
	Number     int
	Name       string
}

type CIActionRequested struct{ Action CIAction }

func (CIAction) isCommand()        {}
func (CIActionRequested) isEvent() {}

func CIBusyKey(c CIAction) string {
	switch c.Kind {
	case CIRerunJob:
		return fmt.Sprintf("ci:%s:job:%d", c.WorktreeID, c.Job)
	case CIRunWorkflow:
		return fmt.Sprintf("ci:%s:workflow:%s", c.WorktreeID, c.Workflow)
	}
	ids := make([]string, len(c.Runs))
	for i, r := range c.Runs {
		ids[i] = fmt.Sprint(r)
	}
	return fmt.Sprintf("ci:%s:%s:%s", c.WorktreeID, c.Kind, strings.Join(ids, ","))
}

func (a *applier) applyCI(c CIAction) error {
	if _, wt := a.s.worktree(c.WorktreeID); wt == nil {
		return NotFoundError{"worktree", c.WorktreeID}
	}
	switch c.Kind {
	case CIRerunFailed, CIRerunAll, CICancel:
		if len(c.Runs) == 0 {
			return ValidationError{"no workflow run"}
		}
	case CIRerunJob:
		if c.Job == 0 {
			return ValidationError{"no job"}
		}
	case CIRunWorkflow:
		if strings.TrimSpace(c.Workflow) == "" || strings.TrimSpace(c.Ref) == "" {
			return ValidationError{"no workflow or branch"}
		}
	default:
		return ValidationError{"unknown CI action"}
	}
	a.emit(CIActionRequested{Action: c})
	return nil
}

func CIRuns(it ApprovalItem) []int64 {
	var out []int64
	_ = json.Unmarshal([]byte(it.Param(CIParamRuns)), &out)
	return out
}

func CIInputs(it ApprovalItem) map[string]string {
	out := map[string]string{}
	_ = json.Unmarshal([]byte(it.Param(CIParamInputs)), &out)
	return out
}
