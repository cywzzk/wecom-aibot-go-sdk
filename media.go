package wecomaibot

import (
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"

	"github.com/cywzzk/wecom-aibot-go-sdk/internal/types"
	"github.com/cywzzk/wecom-aibot-go-sdk/internal/ws"
)

// MediaType 是临时素材类型，对应分片上传 init 的 type 字段。
type MediaType string

const (
	// MediaTypeImage 图片：png/jpg/jpeg/gif，≤10MB。
	MediaTypeImage MediaType = "image"
	// MediaTypeVoice 语音：amr，≤2MB。
	MediaTypeVoice MediaType = "voice"
	// MediaTypeVideo 视频：mp4，≤10MB。
	MediaTypeVideo MediaType = "video"
	// MediaTypeFile 普通文件：≤20MB。
	MediaTypeFile MediaType = "file"
)

// 分片约束（来自文档）：单分片大小与分片数上限。
const (
	mediaChunkSize = 200 * 1024 // 单分片字节数下限，结合 maxChunks 自适应放大
	maxMediaChunks = 100        // 分片数上限
)

// mediaSizeLimit 各类型素材的最大字节数。
var mediaSizeLimit = map[MediaType]int{
	MediaTypeImage: 10 * 1024 * 1024,
	MediaTypeVoice: 2 * 1024 * 1024,
	MediaTypeVideo: 10 * 1024 * 1024,
	MediaTypeFile:  20 * 1024 * 1024,
}

// UploadMedia 通过分片上传临时素材，自动完成 init/chunk/finish 三步串联，返回 media_id。
//
// media_id 有效期 3 天，可用于 SendMessage 主动推送 image/voice/video/file 消息。
// 上传频率限制：30 次/分、1000 次/时；分片数上限 100。
// 文件格式要求：图片 png/jpg/jpeg/gif、语音 amr、视频 mp4。
func (c *Client) UploadMedia(mediaType MediaType, filename string, data []byte) (mediaID string, err error) {
	limit, ok := mediaSizeLimit[mediaType]
	if !ok {
		return "", errors.New("upload media: unknown media type " + string(mediaType))
	}
	if len(data) == 0 {
		return "", errors.New("upload media: empty data")
	}
	if len(data) > limit {
		return "", errors.New("upload media: data size exceeds limit for type " + string(mediaType))
	}

	// 自适应分片大小，保证分片数不超过上限。
	chunkSize := mediaChunkSize
	if n := (len(data) + maxMediaChunks - 1) / maxMediaChunks; n > chunkSize {
		chunkSize = n
	}
	totalChunks := (len(data) + chunkSize - 1) / chunkSize

	sum := md5.Sum(data)
	reqID := ws.GenerateReqID(types.CmdUploadMediaInit)

	uploadID, err := c.uploadInit(reqID, mediaType, filename, len(data), totalChunks, hex.EncodeToString(sum[:]))
	if err != nil {
		return "", err
	}

	for i := 0; i < totalChunks; i++ {
		start := i * chunkSize
		end := start + chunkSize
		if end > len(data) {
			end = len(data)
		}
		if err := c.uploadChunk(reqID, uploadID, i, data[start:end]); err != nil {
			return "", err
		}
	}

	return c.uploadFinish(reqID, uploadID)
}

func (c *Client) uploadInit(reqID string, mediaType MediaType, filename string, totalSize, totalChunks int, md5hex string) (string, error) {
	body := map[string]any{
		"type":         string(mediaType),
		"filename":     filename,
		"total_size":   totalSize,
		"total_chunks": totalChunks,
		"md5":          md5hex,
	}
	ack, err := c.wsManager.SendReply(reqID, body, types.CmdUploadMediaInit)
	if err != nil {
		return "", err
	}
	var resp struct {
		UploadID string `json:"upload_id"`
	}
	if err := unmarshalAckBody(ack, &resp); err != nil {
		return "", err
	}
	if resp.UploadID == "" {
		return "", errors.New("upload media: empty upload_id in init response")
	}
	return resp.UploadID, nil
}

func (c *Client) uploadChunk(reqID, uploadID string, index int, chunk []byte) error {
	body := map[string]any{
		"upload_id":   uploadID,
		"chunk_index": index,
		"base64_data": base64.StdEncoding.EncodeToString(chunk),
	}
	_, err := c.wsManager.SendReply(reqID, body, types.CmdUploadMediaChunk)
	return err
}

func (c *Client) uploadFinish(reqID, uploadID string) (string, error) {
	body := map[string]any{"upload_id": uploadID}
	ack, err := c.wsManager.SendReply(reqID, body, types.CmdUploadMediaFinish)
	if err != nil {
		return "", err
	}
	var resp struct {
		MediaID string `json:"media_id"`
	}
	if err := unmarshalAckBody(ack, &resp); err != nil {
		return "", err
	}
	if resp.MediaID == "" {
		return "", errors.New("upload media: empty media_id in finish response")
	}
	return resp.MediaID, nil
}

// unmarshalAckBody 从回执帧的 body 解析出业务数据。
func unmarshalAckBody(ack *Frame, v any) error {
	if ack == nil || len(ack.Body) == 0 {
		return errors.New("upload media: empty ack body")
	}
	return json.Unmarshal(ack.Body, v)
}
