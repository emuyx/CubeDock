package cli

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"golang.org/x/term"

	"github.com/emuyx/cubedock/internal/core"
	"github.com/emuyx/cubedock/internal/fileutil"
)

func runAccounts(c *client, opts options, stdin io.Reader, out, stderr io.Writer) error {
	if len(opts.positionals) == 0 {
		return listAccounts(c, opts, out)
	}
	switch opts.positionals[0] {
	case "import":
		return importAccount(c, opts, stdin, out)
	case "login":
		return loginAccount(c, opts, stdin, stderr, out)
	case "remove":
		return removeAccount(c, opts, out)
	default:
		return fmt.Errorf("未知账号操作: %s", opts.positionals[0])
	}
}

func listAccounts(c *client, opts options, out io.Writer) error {
	raw, err := c.do(http.MethodGet, "/api/status", nil)
	if err != nil {
		return err
	}
	var status core.Status
	if err := json.Unmarshal(raw, &status); err != nil {
		return err
	}
	if opts.json {
		return writeJSON(out, status.Accounts)
	}
	if len(status.Accounts) == 0 {
		fmt.Fprintln(out, "没有账号")
		return nil
	}
	for _, account := range status.Accounts {
		expires := account.ExpiresAt
		if expires == "" {
			expires = "-"
		}
		fmt.Fprintf(out, "[%d] %-16s %-28s %-16s 到期 %s\n",
			account.Index+1, accountLabel(account), account.Email,
			account.AuthMethod, expires)
		if account.ProfileError != "" {
			fmt.Fprintf(out, "    资料: %s\n", account.ProfileError)
		}
	}
	return nil
}

func importAccount(c *client, opts options, stdin io.Reader, out io.Writer) error {
	if len(opts.positionals) != 1 {
		return errors.New("用法: cubedock accounts import --file FILE [--method ...]")
	}
	path := strings.TrimSpace(opts.file)
	if path == "" {
		return errors.New("accounts import 需要 --file（- 表示标准输入）")
	}
	sauth, err := readInput(path, stdin, 128*1024)
	if err != nil {
		return err
	}
	method := strings.TrimSpace(opts.method)
	if method == "" {
		method = "interop"
	}
	switch method {
	case "interop", "mobile_netease", "mobile_4399":
	default:
		return fmt.Errorf("不支持的登录方式: %s", method)
	}
	body := map[string]any{
		"sauth":       string(sauth),
		"auth_method": method,
		"email":       strings.TrimSpace(opts.email),
		"label":       strings.TrimSpace(opts.label),
		"profile_id":  strings.TrimSpace(opts.profile),
	}
	if opts.replace > 0 {
		body["index"] = opts.replace - 1
	}
	raw, err := c.do(http.MethodPost, "/api/session/import", body)
	if err != nil {
		return err
	}
	return printResponse(out, raw)
}

func loginAccount(c *client, opts options, stdin io.Reader, stderr, out io.Writer) error {
	if len(opts.positionals) != 1 {
		return errors.New("用法: cubedock accounts login --method ... --email ...")
	}
	method := strings.TrimSpace(opts.method)
	if method == "" {
		return errors.New("accounts login 需要 --method interop|mobile_netease|mobile_4399")
	}
	endpoint := ""
	prompt := "网易账号密码: "
	switch method {
	case "interop":
		endpoint = "/api/session/interop-login"
	case "mobile_netease":
		endpoint = "/api/session/mobile-login"
	case "mobile_4399":
		endpoint = "/api/session/4399-login"
		prompt = "4399 账号密码: "
	default:
		return fmt.Errorf("accounts login 不支持登录方式: %s", method)
	}
	email := strings.TrimSpace(opts.email)
	if email == "" {
		return errors.New("accounts login 需要 --email（4399 登录填 4399 账号）")
	}
	password, err := resolveAccountPassword(stdin, stderr, opts.accountStdin, prompt)
	if err != nil {
		return err
	}
	captchaID := strings.TrimSpace(opts.captchaID)
	captcha := strings.TrimSpace(opts.captcha)
	if (captchaID == "") != (captcha == "") {
		return errors.New("--captcha-id 与 --captcha 必须同时提供")
	}
	body := map[string]any{
		"password":   password,
		"label":      strings.TrimSpace(opts.label),
		"profile_id": strings.TrimSpace(opts.profile),
	}
	if method == "mobile_4399" {
		body["username"] = email
		if captchaID != "" {
			body["captcha_id"] = captchaID
			body["captcha"] = captcha
		}
	} else {
		body["email"] = email
	}
	if opts.replace > 0 {
		body["index"] = opts.replace - 1
	}
	raw, err := c.do(http.MethodPost, endpoint, body)
	if err != nil {
		return err
	}
	var status struct {
		Status           string `json:"status"`
		Message          string `json:"message"`
		VerifyURL        string `json:"verify_url"`
		CaptchaID        string `json:"captcha_id"`
		CaptchaImage     string `json:"captcha_image"`
		CaptchaImageType string `json:"captcha_image_type"`
	}
	if json.Unmarshal(raw, &status) == nil {
		switch status.Status {
		case "need_captcha":
			message := status.Message
			if message == "" {
				message = "请输入图形验证码"
			}
			fmt.Fprintf(out, "需要图形验证码：%s\n", message)
			path, err := saveCaptchaImage(status.CaptchaID, status.CaptchaImage, status.CaptchaImageType, opts.captchaOut)
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "验证码已保存：%s\n", path)
			fmt.Fprintln(out, "识别后重新执行本命令，并加上：")
			fmt.Fprintf(out, "  --captcha-id %s --captcha <验证码>\n", status.CaptchaID)
			return nil
		case "need_verify":
			fmt.Fprintf(out, "需要安全验证：%s\n", status.Message)
			if status.VerifyURL != "" {
				fmt.Fprintf(out, "验证地址：%s\n", status.VerifyURL)
			}
			fmt.Fprintln(out, "完成验证后请重新执行本命令。")
			return nil
		}
	}
	return printResponse(out, raw)
}

// saveCaptchaImage writes the base64 captcha returned by the server and
// returns the path. The image is written with 0600 like other state files.
func saveCaptchaImage(id, encoded, imageType, target string) (string, error) {
	if strings.TrimSpace(encoded) == "" {
		return "", errors.New("服务端未返回验证码图片")
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", fmt.Errorf("验证码图片解码失败: %w", err)
	}
	path := strings.TrimSpace(target)
	if path == "" {
		token := sanitizeFileToken(id)
		if token == "" {
			token = time.Now().Format("20060102-150405")
		}
		extension := ".png"
		switch strings.ToLower(strings.TrimSpace(imageType)) {
		case "image/jpeg", "image/jpg":
			extension = ".jpg"
		case "image/gif":
			extension = ".gif"
		case "image/webp":
			extension = ".webp"
		}
		path = "cubedock-4399-captcha-" + token + extension
	}
	if err := fileutil.Replace(path, data, 0600); err != nil {
		return "", err
	}
	return path, nil
}

func sanitizeFileToken(value string) string {
	var builder strings.Builder
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r == '-' || r == '_' {
			builder.WriteRune(r)
		}
	}
	if builder.Len() > 40 {
		return builder.String()[:40]
	}
	return builder.String()
}

func removeAccount(c *client, opts options, out io.Writer) error {
	if len(opts.positionals) != 2 {
		return errors.New("用法: cubedock accounts remove <序号|邮箱|名称>")
	}
	raw, err := c.do(http.MethodGet, "/api/status", nil)
	if err != nil {
		return err
	}
	var status core.Status
	if err := json.Unmarshal(raw, &status); err != nil {
		return err
	}
	account, err := resolveAccount(status.Accounts, opts.positionals[1])
	if err != nil {
		return err
	}
	body := map[string]any{
		"index": account.Index,
		"uid":   account.UID,
		"email": account.Email,
	}
	if _, err := c.do(http.MethodPost, "/api/account/remove", body); err != nil {
		return err
	}
	fmt.Fprintf(out, "已移除账号 %s（序号 %d）\n", accountLabel(account), account.Index+1)
	return nil
}

func resolveAccountPassword(stdin io.Reader, stderr io.Writer, fromStdin bool, prompt string) (string, error) {
	if fromStdin {
		data, err := io.ReadAll(io.LimitReader(stdin, 4096))
		if err != nil {
			return "", err
		}
		value := strings.TrimRight(string(data), "\r\n")
		if value == "" {
			return "", errors.New("标准输入没有账号密码")
		}
		return value, nil
	}
	if value := os.Getenv("CUBEDOCK_ACCOUNT_PASSWORD"); value != "" {
		return value, nil
	}
	if file, ok := stdin.(*os.File); ok && term.IsTerminal(int(file.Fd())) {
		if prompt == "" {
			prompt = "网易账号密码: "
		}
		_, _ = io.WriteString(stderr, prompt)
		raw, err := term.ReadPassword(int(file.Fd()))
		_, _ = io.WriteString(stderr, "\n")
		if err != nil {
			return "", err
		}
		if len(raw) == 0 {
			return "", errors.New("账号密码为空")
		}
		return string(raw), nil
	}
	return "", errors.New("需要账号密码：使用 --account-password-stdin 或设置 CUBEDOCK_ACCOUNT_PASSWORD")
}

func readInput(path string, stdin io.Reader, limit int64) ([]byte, error) {
	if path == "-" {
		return io.ReadAll(io.LimitReader(stdin, limit))
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(io.LimitReader(file, limit))
}

func writeJSON(out io.Writer, value any) error {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	_, err = out.Write(append(raw, '\n'))
	return err
}

func printResponse(out io.Writer, raw []byte) error {
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		_, err := out.Write(append(raw, '\n'))
		return err
	}
	return writeJSON(out, value)
}
