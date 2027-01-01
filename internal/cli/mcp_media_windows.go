package cli

import (
	"bytes"
	"context"
	"errors"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/zixin947/ajk/internal/quiet"
)

type mediaQuery struct {
	InspectRequest
	Path   string `json:"path"`
	Second int    `json:"second,omitempty" jsonschema:"视频取样时间（非负整数秒），图片省略"`
}

func previewMedia(ctx context.Context, s *evidenceSnapshot, q mediaQuery) (any, error) {
	if q.Second < 0 || q.Second > 86400 {
		return nil, errUnavailable
	}
	f, err := s.index.open(q.Path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var data []byte
	switch strings.ToLower(filepath.Ext(q.Path)) {
	case ".jpg", ".jpeg", ".png", ".gif":
		if q.Second != 0 {
			return nil, errUnavailable
		}
		st, err := f.Stat()
		if err != nil || st.Size() > 32<<20 {
			return nil, errUnavailable
		}
		data, err = io.ReadAll(io.LimitReader(f, 32<<20))
		if err != nil {
			return nil, errUnavailable
		}
	case ".mp4", ".m4v", ".mov", ".webm", ".mkv", ".avi":
		if s.index.project.ffmpeg == "" {
			return nil, errors.New("视频预览需要用户在启动时指定 --ffmpeg")
		}
		data, err = videoFrame(ctx, s.index.project.ffmpeg, f, q.Second)
		if err != nil {
			return nil, err
		}
	default:
		return nil, errors.New("仅支持 JPEG、PNG、GIF 和常用视频")
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 32768 || cfg.Height > 32768 || cfg.Width*cfg.Height > 20_000_000 {
		return nil, errUnavailable
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, errUnavailable
	}
	// Re-encode even small images so metadata and appended data never leave.
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	long := max(w, h, 640)
	tw, th := max(1, w*640/long), max(1, h*640/long)
	thumb := image.NewRGBA(image.Rect(0, 0, tw, th))
	for y := range th {
		for x := range tw {
			thumb.Set(x, y, img.At(img.Bounds().Min.X+x*w/tw, img.Bounds().Min.Y+y*h/th))
		}
	}
	var b bytes.Buffer
	if jpeg.Encode(&b, thumb, &jpeg.Options{Quality: 78}) != nil {
		return nil, errUnavailable
	}
	return &mcp.ImageContent{MIMEType: "image/jpeg", Data: b.Bytes()}, nil
}

// Give the decoder only the already verified file handle. No network,
// indirect input files, playlists, user-provided filter strings or paths.
func videoFrame(ctx context.Context, exe string, f *os.File, second int) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	format := "mov"
	switch strings.ToLower(filepath.Ext(f.Name())) {
	case ".mkv", ".webm":
		format = "matroska"
	case ".avi":
		format = "avi"
	}
	for _, input := range []string{"fd", "pipe"} {
		if _, err := f.Seek(0, 0); err != nil || ctx.Err() != nil {
			break
		}
		src := "fd:"
		if input == "pipe" {
			src = "pipe:0"
		}
		cmd := quiet.Run(exec.CommandContext(ctx, exe, "-nostdin", "-loglevel", "error", "-threads", "1",
			"-protocol_whitelist", input, "-f", format, "-i", src, "-ss", strconv.Itoa(second),
			"-map", "0:v:0", "-frames:v", "1", "-vf", "scale=640:640:force_original_aspect_ratio=decrease",
			"-f", "image2pipe", "-c:v", "mjpeg", "pipe:1"))
		cmd.Dir = filepath.Dir(exe)
		cmd.Stdin = f
		pipe, err := cmd.StdoutPipe()
		if err != nil || cmd.Start() != nil {
			break
		}
		b, err := io.ReadAll(io.LimitReader(pipe, (2<<20)+1))
		pipe.Close()
		if cmd.Wait() == nil && err == nil && len(b) > 0 && len(b) <= 2<<20 {
			return b, nil
		}
	}
	return nil, errors.New("未取得视频帧，请检查解码器、视频格式和指定秒数")
}
