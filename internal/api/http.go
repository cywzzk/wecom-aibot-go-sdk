package api

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"time"

	"github.com/cywzzk/wecom-aibot-go-sdk/internal/logger"
)

var (
	reFilenameUTF8 = regexp.MustCompile(`(?i)filename\*=UTF-8''([^;\s]+)`)
	reFilename     = regexp.MustCompile(`(?i)filename="?([^";\s]+)"?`)
)

// Client 仅负责文件下载等 HTTP 辅助功能，消息收发均走 WebSocket 通道。
type Client struct {
	log  logger.Logger
	http *http.Client
}

// NewClient 创建 HTTP 文件下载客户端，timeout 为请求总超时。
func NewClient(log logger.Logger, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &Client{
		log:  log,
		http: &http.Client{Timeout: timeout},
	}
}

// DownloadFileRaw 下载文件，返回原始字节及从 Content-Disposition 解析出的文件名。
func (c *Client) DownloadFileRaw(ctx context.Context, fileURL string) ([]byte, string, error) {
	c.log.Info("Downloading file...")

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fileURL, nil)
	if err != nil {
		return nil, "", err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		c.log.Error("File download failed:", err)
		return nil, "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("download file: unexpected status %d", resp.StatusCode)
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		c.log.Error("File download failed:", err)
		return nil, "", err
	}

	filename := parseFilename(resp.Header.Get("Content-Disposition"))
	c.log.Info("File downloaded successfully")
	return data, filename, nil
}

// parseFilename 从 Content-Disposition 头解析文件名，优先 RFC 5987 (filename*=UTF-8”)，
// 其次普通 filename=。解析失败返回空字符串。
func parseFilename(contentDisposition string) string {
	if contentDisposition == "" {
		return ""
	}
	if m := reFilenameUTF8.FindStringSubmatch(contentDisposition); m != nil {
		if decoded, err := url.QueryUnescape(m[1]); err == nil {
			return decoded
		}
		return m[1]
	}
	if m := reFilename.FindStringSubmatch(contentDisposition); m != nil {
		if decoded, err := url.QueryUnescape(m[1]); err == nil {
			return decoded
		}
		return m[1]
	}
	return ""
}
