package memory

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/client/ui"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	"github.com/hcd233/aris-maas/internal/common/memoryview"
)

type Preview struct {
	Host                string
	UserID              uint
	Project, Action, ID string
	Kind                enum.MemoryKind
	Version             int64
	Before, After       memoryview.Text
	OldStatus, Status   enum.TaskStatus
	Quota               []memoryview.Partition
}

func prompt(in *bufio.Reader, out io.Writer, label string) (string, error) {
	if _, e := fmt.Fprint(out, label); e != nil {
		return constant.EmptyString, ierr.ErrInternal
	}
	line, e := in.ReadString('\n')
	if e != nil {
		return constant.EmptyString, Failure(constant.MemoryCanceled)
	}
	return strings.TrimSuffix(strings.TrimSuffix(line, constant.NewlineLF), constant.CarriageReturn), nil
}

func (o *WriteOptions) input(in *bufio.Reader, tty io.Writer) error {
	var err error
	if o.Group == constant.CLIMemoryGroup {
		o.Title, err = prompt(in, tty, i18n.T(constant.MemoryMsgTitlePrompt))
		if err != nil {
			return err
		}
		o.HasTitle = true
	}
	if o.Group != constant.CLIPreferenceGroup {
		o.Description, err = prompt(in, tty, i18n.T(constant.MemoryMsgDescriptionPrompt))
		if err != nil {
			return err
		}
		o.HasDescription = true
	}
	if o.Group == constant.CLIProjectGroup {
		return nil
	}
	var lines []string
	label := i18n.T(constant.MemoryMsgBodyPrompt)
	for {
		line, e := prompt(in, tty, label)
		if e != nil {
			return e
		}
		if line == constant.MemoryEndOfText {
			break
		}
		lines = append(lines, line)
		label = constant.EmptyString
	}
	o.Text = strings.Join(lines, constant.NewlineLF)
	o.HasText = true
	return nil
}

func (d *markdown) change(label string, text memoryview.Text, status enum.TaskStatus) {
	d.add(constant.MemorySectionPrefix+i18n.T(label), constant.EmptyString)
	d.field(constant.MemoryMsgTitle, text.Title)
	d.field(constant.MemoryMsgDescription, text.Description)
	d.field(constant.MemoryMsgStatus, string(status))
	d.body(constant.MemoryMsgBody, text.Body)
}

func confirm(ctx context.Context, in *bufio.Reader, tty io.Writer, p Preview) error {
	d := heading(constant.MemoryMsgPreview)
	d.field(constant.MemoryMsgHost, ui.ServerOrigin(p.Host))
	d.field(constant.MemoryMsgUser, strconv.FormatUint(uint64(p.UserID), constant.DecimalBase))
	d.field(constant.MemoryMsgAction, p.Action)
	d.field(constant.MemoryMsgProject, p.Project)
	if p.Action == constant.MemoryDelete || p.Action == constant.MemoryUpdate {
		d.field(constant.MemoryMsgID, p.ID)
	}
	d.field(constant.MemoryMsgKind, string(p.Kind))
	d.field(constant.MemoryMsgVersion, strconv.FormatInt(p.Version, constant.DecimalBase))
	if len(p.Quota) != constant.MemoryEmptyCount {
		d.quotas(p.Quota)
	}
	if p.Action != constant.MemoryProjectCreate && p.Action != constant.MemoryPublish {
		d.change(constant.MemoryMsgBefore, p.Before, p.OldStatus)
	}
	if p.Action != constant.MemoryProjectDelete && p.Action != constant.MemoryDelete && p.Action != constant.MemoryPreferenceClear {
		d.change(constant.MemoryMsgAfter, p.After, p.Status)
	}
	if _, err := fmt.Fprintln(tty, d); err != nil {
		return ierr.ErrInternal
	}
	// 同一终端还可能有上一段粘贴的剩余行，不能用固定口令确认。
	code := uuid.NewString()[:constant.MemoryConfirmationLength]
	answer := code
	question := i18n.T(constant.MemoryMsgConfirmPrompt)
	if p.Action == constant.MemoryProjectDelete {
		answer = p.Project + constant.MemorySeparator + code
		question = i18n.T(constant.MemoryMsgDeletePrompt)
	}
	line, e := prompt(in, tty, fmt.Sprintf(question, code))
	if e != nil || line != answer || ctx.Err() != nil {
		return Failure(constant.MemoryCanceled)
	}
	return nil
}
