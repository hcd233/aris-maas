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
func writeDeletionPreview(out io.Writer, p Preview, jsonMode bool) error {
	plan := deletionPreview{DryRun: true, Action: p.Action, Project: p.Project, Version: p.Version}
	if p.Action == memoryDelete {
		plan.ID = p.ID
	}
	if jsonMode {
		return ui.JSONEncoder(out).Encode(plan)
	}
	d := heading(msgDryRun)
	d.field(msgAction, plan.Action)
	d.field(msgProject, plan.Project)
	d.field(msgID, plan.ID)
	d.field(msgVersion, strconv.FormatInt(plan.Version, decimalBase))
	_, err := fmt.Fprintln(out, d)
	return err
}

func Message(err error, jsonMode bool, example string) string {
	e, ok := errors.AsType[*api.MemoryError](err)
	if !ok {
		e = &api.MemoryError{MemoryDiagnostic: &dto.MemoryDiagnostic{Reason: invalidInput}}
	}
	switch e.Reason {
	case invalidInput, projectRequired, versionRequired, invalidVersion, invalidLimit, invalidKind, invalidStatus,
		emptyPatch, conflictingInput, invalidText, invalidProject, invalidPreference, terminalRequired, confirmationRequired:
	default:
		example = emptyText
	}
	if jsonMode {
		var data strings.Builder
		if err := ui.JSONEncoder(&data).Encode(diagnostic{MemoryError: e, Example: example}); err != nil {
			return ierr.ErrDTOMarshal.Error()
		}
		return strings.TrimSuffix(data.String(), lineFeed)
	}
	d := heading(msgFailure)
	d.field(msgReason, e.Reason)
	d.field(msgTrace, e.TraceID)
	switch e.Reason {
	case pendingMismatch:
		d.add(emptyText, i18n.T(msgPendingMismatch))
		if r := e.PreviousReceipt; r != nil && r.State == stateCreated {
			d.field(msgID, r.ID)
			d.field(msgVersion, strconv.FormatInt(r.Version, decimalBase))
		}
	case confirmationRequired:
		d.add(emptyText, i18n.T(msgConfirmHint))
	case terminalRequired:
		d.add(emptyText, i18n.T(msgTerminalHint))
	}
	if v := e.QuotaViolation; v != nil {
		d.field(msgKind, string(v.Kind))
		d.field(msgDimension, v.Dimension)
		d.field(msgUsage, fmt.Sprintf(ratioFormat, v.Used, v.Limit))
		d.field(msgDelta, strconv.Itoa(v.Delta))
		d.field(msgRemaining, strconv.Itoa(v.Remaining))
		d.field(msgOverBy, strconv.Itoa(v.OverBy))
	}
	if example != emptyText {
		d.body(msgExample, example)
	}
	return d.String()
}
