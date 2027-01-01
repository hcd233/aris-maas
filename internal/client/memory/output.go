package memory

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/hcd233/aris-maas/internal/client/api"
	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/client/ui"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	"github.com/hcd233/aris-maas/internal/dto"
)

type Result interface{ Result() dto.MemoryResult }

func WriteResult(out io.Writer, result Result, jsonMode bool) error {
	var err error
	if jsonMode {
		err = ui.JSONEncoder(out).Encode(result)
	} else {
		doc, renderErr := resultMarkdown(result)
		if renderErr != nil {
			return renderErr
		}
		_, err = fmt.Fprintln(out, doc)
	}
	if err != nil {
		return errors.Join(Failure(constant.MemoryOutputFailed), err)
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
func writeDeletionPreview(out io.Writer, p Preview, jsonMode bool) error {
	plan := deletionPreview{DryRun: true, Action: p.Action, Project: p.Project, Version: p.Version}
	if p.Action == constant.MemoryDelete {
		plan.ID = p.ID
	}
	if jsonMode {
		return ui.JSONEncoder(out).Encode(plan)
	}
	d := heading(constant.MemoryMsgDryRun)
	d.field(constant.MemoryMsgAction, plan.Action)
	d.field(constant.MemoryMsgProject, plan.Project)
	d.field(constant.MemoryMsgID, plan.ID)
	d.field(constant.MemoryMsgVersion, strconv.FormatInt(plan.Version, constant.DecimalBase))
	_, err := fmt.Fprintln(out, d)
	return err
}

func Message(err error, jsonMode bool, example string) string {
	e, ok := errors.AsType[*api.MemoryError](err)
	if !ok {
		e = &api.MemoryError{MemoryDiagnostic: &dto.MemoryDiagnostic{Reason: constant.MemoryInvalidInput}}
	}
	switch e.Reason {
	case constant.MemoryInvalidInput, constant.MemoryProjectRequired,
		constant.MemoryVersionRequired, constant.MemoryInvalidVersion,
		constant.MemoryInvalidLimit, constant.MemoryInvalidKind,
		constant.MemoryInvalidStatus,
		constant.MemoryEmptyPatch, constant.MemoryConflictingInput,
		constant.MemoryInvalidText, constant.MemoryInvalidProject,
		constant.MemoryInvalidPreference, constant.MemoryTerminalRequired,
		constant.MemoryConfirmationRequired:
	default:
		example = constant.EmptyString
	}
	if jsonMode {
		var data strings.Builder
		if err := ui.JSONEncoder(&data).Encode(diagnostic{MemoryError: e, Example: example}); err != nil {
			return ierr.ErrDTOMarshal.Error()
		}
		return strings.TrimSuffix(data.String(), constant.NewlineLF)
	}
	d := heading(constant.MemoryMsgFailure)
	d.field(constant.MemoryMsgReason, e.Reason)
	d.field(constant.MemoryMsgTrace, e.TraceID)
	switch e.Reason {
	case constant.MemoryPendingMismatch:
		d.add(constant.EmptyString, i18n.T(constant.MemoryMsgPendingMismatch))
		if r := e.PreviousReceipt; r != nil && r.State == enum.MemoryCreationCreated {
			d.field(constant.MemoryMsgID, r.ID)
			d.field(constant.MemoryMsgVersion, strconv.FormatInt(r.Version, constant.DecimalBase))
		}
	case constant.MemoryConfirmationRequired:
		d.add(constant.EmptyString, i18n.T(constant.MemoryMsgConfirmHint))
	case constant.MemoryTerminalRequired:
		d.add(constant.EmptyString, i18n.T(constant.MemoryMsgTerminalHint))
	}
	if v := e.QuotaViolation; v != nil {
		d.field(constant.MemoryMsgKind, string(v.Kind))
		d.field(constant.MemoryMsgDimension, v.Dimension)
		d.field(constant.MemoryMsgUsage, fmt.Sprintf(constant.MemoryRatioFormat, v.Used, v.Limit))
		d.field(constant.MemoryMsgDelta, strconv.Itoa(v.Delta))
		d.field(constant.MemoryMsgRemaining, strconv.Itoa(v.Remaining))
		d.field(constant.MemoryMsgOverBy, strconv.Itoa(v.OverBy))
	}
	if example != constant.EmptyString {
		d.body(constant.MemoryMsgExample, example)
	}
	return d.String()
}
