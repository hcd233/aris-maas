package memory

import (
	"errors"
	"fmt"
	"io"

	"github.com/bytedance/sonic"
	"github.com/hcd233/aris-mass/internal/client/api"
	"github.com/hcd233/aris-mass/internal/common/ierr"
	"github.com/hcd233/aris-mass/internal/dto"
)

type Result interface{ Result() dto.MemoryResult }

func WriteResult(out io.Writer, result Result, jsonMode bool) error {
	var data []byte
	var err error
	if jsonMode {
		data, err = sonic.Marshal(result)
	} else {
		data, err = sonic.MarshalIndent(result, emptyText, jsonIndent)
	}
	if err != nil {
		return ierr.ErrDTOMarshal
	}
	if _, err := fmt.Fprintln(out, string(data)); err != nil {
		return errors.Join(Failure(outputFailed), err)
	}
	return nil
}

type deletionPreview struct {
	DryRun  bool   `json:"dryRun"`
	Action  string `json:"action"`
	Project string `json:"project,omitempty"`
	ID      string `json:"id,omitempty"`
	Version int64  `json:"version"`
}

type diagnostic struct {
	*api.MemoryError
	Example string `json:"example,omitempty"`
}

// 只输出删除目标，不把终端确认用的正文、身份和配额详情写入管道。
func writeDeletionPreview(out io.Writer, p Preview) error {
	plan := deletionPreview{DryRun: true, Action: p.Action, Project: p.Project, Version: p.Version}
	if p.Action == memoryDelete {
		plan.ID = p.ID
	}
	return sonic.ConfigDefault.NewEncoder(out).Encode(plan)
}

func Message(err error, jsonMode bool, example string) string {
	var e *api.MemoryError
	if !errors.As(err, &e) {
		e = &api.MemoryError{MemoryDiagnostic: &dto.MemoryDiagnostic{Reason: invalidInput}}
	}
	switch e.Reason {
	case invalidInput, projectRequired, versionRequired, invalidVersion, invalidLimit, invalidKind, invalidStatus,
		emptyPatch, conflictingInput, invalidText, invalidProject, invalidPreference, terminalRequired:
	default:
		example = emptyText
	}
	if jsonMode || e.QuotaViolation != nil {
		data, marshalErr := sonic.MarshalString(diagnostic{MemoryError: e, Example: example})
		if marshalErr != nil {
			return ierr.ErrDTOMarshal.Error()
		}
		return data
	}
	if example != emptyText {
		return e.Reason + lineFeed + example
	}
	return e.Reason
}
