// Package book 提供本地 TXT 小说的安全读取与字符编码归一化。
package book

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
	textunicode "golang.org/x/text/encoding/unicode"
	"golang.org/x/text/transform"
)

// maxBookSize 限制单次载入的文本大小，避免错误选择超大文件后占满桌面进程内存。
const maxBookSize int64 = 128 << 20

// FileInfo 是无需读取正文即可获得的本地 TXT 元数据。
// 书架导入和完整阅读共用同一套路径、扩展名与大小校验，避免两处规则逐渐分叉。
type FileInfo struct {
	Path string
	Name string
	Size int64
}

// Document 是后端完成解码与章节识别后的阅读快照。
// 前端只消费结构化章节，避免传输完整文本后再次复制并执行一套业务解析逻辑。
type Document struct {
	Path     string    `json:"path"`
	Name     string    `json:"name"`
	Encoding string    `json:"encoding"`
	Size     int64     `json:"size"`
	Chapters []Chapter `json:"chapters"`
}

// Service 暴露本地小说读取能力给 Wails 前端。
type Service struct{}

// New 创建无状态的小说读取服务。
func New() *Service {
	return &Service{}
}

// Read 读取用户已通过原生文件对话框选择的 TXT 文件，统一解码并在后端完成章节识别。
func (s *Service) Read(ctx context.Context, path string) (Document, error) {
	return s.ReadWithLimit(ctx, path, maxBookSize)
}

// ReadWithLimit 使用调用方给定的字节上限读取并解析 TXT。
// 同步服务必须让 HTTP 上传限制与解析限制保持一致，否则已接收的合法文件可能在解析阶段被意外拒绝。
func (s *Service) ReadWithLimit(ctx context.Context, path string, maxSize int64) (Document, error) {
	if err := ctx.Err(); err != nil {
		return Document{}, err
	}

	fileInfo, err := inspectWithLimit(path, maxSize)
	if err != nil {
		return Document{}, err
	}

	raw, err := os.ReadFile(fileInfo.Path)
	if err != nil {
		return Document{}, fmt.Errorf("read book: %w", err)
	}
	text, encodingName, err := decodeText(raw)
	if err != nil {
		return Document{}, err
	}

	return Document{
		Path:     fileInfo.Path,
		Name:     fileInfo.Name,
		Encoding: encodingName,
		Size:     fileInfo.Size,
		Chapters: parseNovel(text),
	}, nil
}

// Inspect 校验并返回本地 TXT 元数据，但不会读取或解析正文。
func Inspect(path string) (FileInfo, error) {
	return inspectWithLimit(path, maxBookSize)
}

func inspectWithLimit(path string, maxSize int64) (FileInfo, error) {
	if maxSize <= 0 {
		return FileInfo{}, errors.New("book size limit must be positive")
	}
	cleanPath := filepath.Clean(strings.TrimSpace(path))
	if cleanPath == "." || strings.ToLower(filepath.Ext(cleanPath)) != ".txt" {
		return FileInfo{}, errors.New("only .txt files are supported")
	}

	info, err := os.Stat(cleanPath)
	if err != nil {
		return FileInfo{}, fmt.Errorf("stat book: %w", err)
	}
	if !info.Mode().IsRegular() {
		return FileInfo{}, errors.New("selected path is not a regular file")
	}
	if info.Size() > maxSize {
		return FileInfo{}, fmt.Errorf("book exceeds %d MB limit", maxSize>>20)
	}

	return FileInfo{
		Path: cleanPath,
		Name: strings.TrimSuffix(info.Name(), filepath.Ext(info.Name())),
		Size: info.Size(),
	}, nil
}

// decodeText 按 BOM、合法 UTF-8、GB18030 的顺序解码。
// 中文网文 TXT 常缺少编码声明，因此 GB18030 作为最后兜底比系统区域设置更稳定。
func decodeText(raw []byte) (string, string, error) {
	switch {
	case len(raw) >= 3 && raw[0] == 0xEF && raw[1] == 0xBB && raw[2] == 0xBF:
		return string(raw[3:]), "UTF-8 BOM", nil
	case len(raw) >= 2 && raw[0] == 0xFF && raw[1] == 0xFE:
		decoded, _, err := transform.Bytes(textunicode.UTF16(textunicode.LittleEndian, textunicode.ExpectBOM).NewDecoder(), raw)
		if err != nil {
			return "", "", fmt.Errorf("decode UTF-16 LE: %w", err)
		}
		return string(decoded), "UTF-16 LE", nil
	case len(raw) >= 2 && raw[0] == 0xFE && raw[1] == 0xFF:
		decoded, _, err := transform.Bytes(textunicode.UTF16(textunicode.BigEndian, textunicode.ExpectBOM).NewDecoder(), raw)
		if err != nil {
			return "", "", fmt.Errorf("decode UTF-16 BE: %w", err)
		}
		return string(decoded), "UTF-16 BE", nil
	case utf8.Valid(raw):
		return string(raw), "UTF-8", nil
	default:
		decoded, _, err := transform.Bytes(simplifiedchinese.GB18030.NewDecoder(), raw)
		if err != nil {
			return "", "", fmt.Errorf("decode GB18030: %w", err)
		}
		return string(decoded), "GB18030", nil
	}
}
