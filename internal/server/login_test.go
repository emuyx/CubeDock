package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/emuyx/cubedock/internal/m4399login"
)

type fake4399CaptchaFail struct{}

func (fake4399CaptchaFail) Login(context.Context, string, string, string, string) (map[string]any, error) {
	return nil, &m4399login.CaptchaFailure{Err: errors.New("获取 4399 验证码图片失败: timeout")}
}

// A 4399 captcha failure keeps the structured marker in a response header so
// the console can keep the captcha panel visible without matching message text.
func TestLogin4399CaptchaFailureSetsErrorCode(t *testing.T) {
	handler := newConsoleTestHandler(t)
	handler.m4399 = fake4399CaptchaFail{}
	request := httptest.NewRequest(http.MethodPost, "/api/session/4399-login",
		strings.NewReader(`{"username":"user","password":"pass"}`))
	request.RemoteAddr = "127.0.0.1:4000"
	recorder := httptest.NewRecorder()
	handler.login4399(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if got := recorder.Header().Get("X-Error-Code"); got != "captcha" {
		t.Fatalf("X-Error-Code = %q, want captcha", got)
	}
}
