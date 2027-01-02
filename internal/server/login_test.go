package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/emuyx/cubedock/internal/core"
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

type fake4399Capture struct {
	password string
	calls    int
}

func (f *fake4399Capture) Login(_ context.Context, _ string, password, _, _ string) (map[string]any, error) {
	f.calls++
	f.password = password
	return nil, errors.New("登录失败（测试）")
}

type fakeMobileCapture struct {
	password string
	calls    int
}

func (f *fakeMobileCapture) Login(_ context.Context, _ string, password string) (map[string]any, error) {
	f.calls++
	f.password = password
	return nil, errors.New("登录失败（测试）")
}

// The console never receives the saved password plaintext: an update-login
// request with an empty password falls back to the stored value server-side.
func TestLoginUsesSavedPasswordOnUpdate(t *testing.T) {
	handler := newConsoleTestHandler(t)
	if _, err := handler.accounts.AddAccount("token-a", core.AccountMeta{
		Email: "a@example.com", Name: "Alice", UID: "123456789",
	}); err != nil {
		t.Fatal(err)
	}
	if err := handler.accounts.SaveAccountPassword(0, "saved-secret"); err != nil {
		t.Fatal(err)
	}

	login4399 := &fake4399Capture{}
	handler.m4399 = login4399
	request := httptest.NewRequest(http.MethodPost, "/api/session/4399-login",
		strings.NewReader(`{"username":"user","password":"","index":0}`))
	request.RemoteAddr = "127.0.0.1:4000"
	recorder := httptest.NewRecorder()
	handler.login4399(recorder, request)
	if login4399.calls != 1 || login4399.password != "saved-secret" {
		t.Fatalf("4399 login password = %q (calls %d), want the saved password", login4399.password, login4399.calls)
	}

	mobile := &fakeMobileCapture{}
	handler.mobile = mobile
	request = httptest.NewRequest(http.MethodPost, "/api/session/mobile-login",
		strings.NewReader(`{"email":"a@example.com","password":"","index":0}`))
	request.RemoteAddr = "127.0.0.1:4000"
	recorder = httptest.NewRecorder()
	handler.mobileLogin(recorder, request)
	if mobile.calls != 1 || mobile.password != "saved-secret" {
		t.Fatalf("mobile login password = %q (calls %d), want the saved password", mobile.password, mobile.calls)
	}

	// A new-account login (no index) still requires an explicit password.
	explicit := &fakeMobileCapture{}
	handler.mobile = explicit
	request = httptest.NewRequest(http.MethodPost, "/api/session/mobile-login",
		strings.NewReader(`{"email":"b@example.com","password":""}`))
	request.RemoteAddr = "127.0.0.1:4000"
	recorder = httptest.NewRecorder()
	handler.mobileLogin(recorder, request)
	if recorder.Code != http.StatusBadRequest || explicit.calls != 0 {
		t.Fatalf("new-account login without password: status %d, calls %d", recorder.Code, explicit.calls)
	}
}

func TestAccountPasswordEndpointReturnsSavedFlagOnly(t *testing.T) {
	handler := newConsoleTestHandler(t)
	if _, err := handler.accounts.AddAccount("token-a", core.AccountMeta{
		Email: "a@example.com", Name: "Alice", UID: "123456789",
	}); err != nil {
		t.Fatal(err)
	}
	if err := handler.accounts.SaveAccountPassword(0, "saved-secret"); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, "/api/account/password?index=0", nil)
	request.RemoteAddr = "127.0.0.1:4000"
	recorder := httptest.NewRecorder()
	handler.accountPassword(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if strings.Contains(recorder.Body.String(), "saved-secret") {
		t.Fatalf("response leaked the saved password: %s", recorder.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["saved"] != true {
		t.Fatalf("body = %v", body)
	}
	if _, ok := body["password"]; ok {
		t.Fatalf("response still carries a password field: %v", body)
	}
}
