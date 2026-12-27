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
	_, err = fmt.Fprintln(out, string(data))
	return err
}

func Message(err error, jsonMode bool) string {
	var e *api.MemoryError
	if !errors.As(err, &e) {
		e = &api.MemoryError{MemoryDiagnostic: &dto.MemoryDiagnostic{Reason: invalidInput}}
	}
	if jsonMode || e.QuotaViolation != nil {
		data, marshalErr := sonic.MarshalString(e)
		if marshalErr != nil {
			return ierr.ErrDTOMarshal.Error()
		}
		return data
	}
	return e.Reason
}
