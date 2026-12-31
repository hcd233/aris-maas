package api_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bytedance/sonic"
	"github.com/danielgtaylor/huma/v2"
	"github.com/gofiber/fiber/v3"

	"github.com/hcd233/aris-maas/internal/api"
	"github.com/hcd233/aris-maas/internal/api/response"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/dto"
)

func TestNewHumaAPIRejectsDuplicateJSONKeys(t *testing.T) {
	t.Parallel()
	app := api.NewFiberApp()
	handler := func(context.Context, *dto.CreateShareReq) (*dto.HTTPResponse[dto.CreateShareRsp], error) {
		return response.WrapHTTPResponse(dto.CreateShareRsp{ShareID: "shared"}, nil)
	}
	huma.Post(api.NewHumaAPI(app), "/share", handler)

	for _, tc := range []struct {
		body     string
		wantCode int
	}{
		{body: `{"sessionId":1}`},
		{body: `{"sessionId":1,"sessionId":2}`, wantCode: constant.BizErrorCodeBadRequest},
		{body: `{"sessionId":0}`, wantCode: constant.BizErrorCodeBadRequest},
	} {
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodPost,
			"/share",
			strings.NewReader(tc.body),
		)
		req.Header.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		var out dto.CreateShareRsp
		err = sonic.ConfigDefault.NewDecoder(resp.Body).Decode(&out)
		_ = resp.Body.Close()
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: status=%d, decode error=%v", tc.body, resp.StatusCode, err)
		}
		if tc.wantCode == 0 {
			if out.Error != nil || out.ShareID != "shared" {
				t.Errorf("valid request: unexpected response %+v", out)
			}
			continue
		}
		if out.Error == nil || out.Error.Code != tc.wantCode || out.ShareID != "" {
			t.Errorf("%s: want business error %d, got %+v", tc.body, tc.wantCode, out)
		}
	}
}
