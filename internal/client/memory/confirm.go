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
		return emptyText, ierr.ErrInternal
	}
	line, e := in.ReadString('\n')
	if e != nil {
		return emptyText, Failure(canceled)
	}
	return strings.TrimSuffix(strings.TrimSuffix(line, lineFeed), carriageReturn), nil
}

func (o *WriteOptions) input(in *bufio.Reader, tty io.Writer) error {
	var err error
	if o.Group == memoryGroup {
		o.Title, err = prompt(in, tty, i18n.T(msgTitlePrompt))
		if err != nil {
			return err
		}
		o.HasTitle = true
	}
	if o.Group != preferenceGroup {
		o.Description, err = prompt(in, tty, i18n.T(msgDescriptionPrompt))
		if err != nil {
			return err
		}
		o.HasDescription = true
	}
	if o.Group == projectGroup {
		return nil
	}
	var lines []string
	label := i18n.T(msgBodyPrompt)
	for {
		line, e := prompt(in, tty, label)
		if e != nil {
			return e
		}
		if line == endOfText {
			break
		}
		lines = append(lines, line)
		label = emptyText
	}
	o.Text = strings.Join(lines, lineFeed)
	o.HasText = true
	return nil
}

func (d *markdown) change(label string, text memoryview.Text, status enum.TaskStatus) {
	d.add(sectionPrefix+i18n.T(label), emptyText)
	d.field(msgTitle, text.Title)
	d.field(msgDescription, text.Description)
	d.field(msgStatus, string(status))
	d.body(msgBody, text.Body)
}

func confirm(ctx context.Context, in *bufio.Reader, tty io.Writer, p Preview) error {
	d := heading(msgPreview)
	d.field(msgHost, ui.ServerOrigin(p.Host))
	d.field(msgUser, strconv.FormatUint(uint64(p.UserID), decimalBase))
	d.field(msgAction, p.Action)
	d.field(msgProject, p.Project)
	if p.Action == memoryDelete || p.Action == memoryUpdate {
		d.field(msgID, p.ID)
	}
	d.field(msgKind, string(p.Kind))
	d.field(msgVersion, strconv.FormatInt(p.Version, decimalBase))
	if len(p.Quota) != emptyCount {
		d.quotas(p.Quota)
	}
	if p.Action != projectCreate && p.Action != memoryPublish {
		d.change(msgBefore, p.Before, p.OldStatus)
	}
	if p.Action != projectDelete && p.Action != memoryDelete && p.Action != preferenceClear {
		d.change(msgAfter, p.After, p.Status)
	}
	if _, err := fmt.Fprintln(tty, d); err != nil {
		return ierr.ErrInternal
	}
	// 同一终端还可能有上一段粘贴的剩余行，不能用固定口令确认。
	code := uuid.NewString()[:confirmationLength]
	answer := code
	question := i18n.T(msgConfirmPrompt)
	if p.Action == projectDelete {
		answer = p.Project + separator + code
		question = i18n.T(msgDeletePrompt)
	}
	line, e := prompt(in, tty, fmt.Sprintf(question, code))
	if e != nil || line != answer || ctx.Err() != nil {
		return Failure(canceled)
	}
	return nil
}
