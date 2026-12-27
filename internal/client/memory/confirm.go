package memory

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/bytedance/sonic"
	"github.com/google/uuid"
	"github.com/hcd233/aris-mass/internal/client/i18n"
	"github.com/hcd233/aris-mass/internal/common/enum"
	"github.com/hcd233/aris-mass/internal/common/ierr"
	"github.com/hcd233/aris-mass/internal/common/memoryview"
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
		o.Title, err = prompt(in, tty, i18n.Text(titlePromptEN, titlePromptZH))
		if err != nil {
			return err
		}
		o.HasTitle = true
	}
	if o.Group != preferenceGroup {
		o.Description, err = prompt(in, tty, i18n.Text(descriptionPromptEN, descriptionPromptZH))
		if err != nil {
			return err
		}
		o.HasDescription = true
	}
	if o.Group == projectGroup {
		return nil
	}
	var lines []string
	label := i18n.Text(bodyPromptEN, bodyPromptZH)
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

func confirm(ctx context.Context, in *bufio.Reader, tty io.Writer, p Preview) error {
	data, err := sonic.MarshalIndent(p, emptyText, jsonIndent)
	if err != nil {
		return ierr.ErrDTOMarshal
	}
	if _, err = fmt.Fprintln(tty, string(data)); err != nil {
		return ierr.ErrInternal
	}
	// 同一终端还可能有上一段粘贴的剩余行，不能用固定口令确认。
	code := uuid.NewString()[:confirmationLength]
	answer := code
	question := i18n.Text(confirmPromptEN, confirmPromptZH)
	if p.Action == projectDelete {
		answer = p.Project + separator + code
		question = i18n.Text(deletePromptEN, deletePromptZH)
	}
	line, e := prompt(in, tty, fmt.Sprintf(question, code))
	if e != nil || line != answer || ctx.Err() != nil {
		return Failure(canceled)
	}
	return nil
}
