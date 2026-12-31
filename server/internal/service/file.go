package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	"flec_blog/internal/dto"
	"flec_blog/internal/model"
	"flec_blog/internal/repository"
	"flec_blog/pkg/upload"
	"flec_blog/pkg/utils"
	"gorm.io/gorm"
)

// FileService 文件服务
type FileService struct {
	fileRepo      *repository.FileRepository
	uploadManager *upload.Manager
}

// NewFileService 创建文件服务
func NewFileService(fileRepo *repository.FileRepository, uploadManager *upload.Manager) *FileService {
	return &FileService{
		fileRepo:      fileRepo,
		uploadManager: uploadManager,
	}
}

// ============ 通用服务 ============

// UploadFromReader 从Reader上传文件
func (s *FileService) UploadFromReader(reader io.Reader, originalName, fileType string, uploadType upload.Type, userID uint, host string) (string, error) {
	// 读取文件数据并计算hash
	data, fileHash, err := s.uploadManager.HandleUploadFromReader(reader)
	if err != nil {
		return "", fmt.Errorf("读取文件失败: %w", err)
	}

	// 保存文件数据（使用相对路径）
	fileInfo, err := s.uploadManager.SaveFileData(data, fileHash, originalName, fileType, uploadType, userID, host, s.fileRepo.PathInTrash)
	if err != nil {
		return "", fmt.Errorf("保存文件失败: %w", err)
	}

	// 创建数据库记录
	file := s.createFileFromUploadInfo(fileInfo)
	file.Status = 0 // 默认未使用

	if err := s.fileRepo.Create(file); err != nil {
		_ = s.removeFile(*file)
		return "", fmt.Errorf("保存记录失败: %w", err)
	}

	return file.FileURL, nil
}

// MarkAsUsed 标记文件为使用中
func (s *FileService) MarkAsUsed(fileUrl string) error {
	if fileUrl == "" {
		return nil
	}
	return s.fileRepo.UpdateStatus(fileUrl, 1)
}

// MarkAsUnused 标记文件为未使用
func (s *FileService) MarkAsUnused(fileUrl string) error {
	if fileUrl == "" {
		return nil
	}
	return s.fileRepo.UpdateStatus(fileUrl, 0)
}

// ============ 前台服务 ============

// UploadForWeb 前台文件上传
func (s *FileService) UploadForWeb(req *upload.Request, host string) (*dto.FileUploadForWebResponse, error) {
	// 文件大小限制（从配置获取，单位MB）
	maxFileSizeMB := s.uploadManager.GetMaxFileSize()
	if maxFileSizeMB <= 0 {
		maxFileSizeMB = 5 // 默认 5MB
	}
	maxWebFileSize := maxFileSizeMB * 1024 * 1024
	if req.File.Size > maxWebFileSize {
		return nil, fmt.Errorf("文件大小超出限制，前台上传最大允许 %dMB", maxFileSizeMB)
	}

	// 文件类型白名单验证（具体场景限制由前端控制）
	contentType := req.File.Header.Get("Content-Type")
	allowedTypes := map[string]bool{
		"image/jpeg":         true,
		"image/jpg":          true,
		"image/png":          true,
		"image/gif":          true,
		"image/webp":         true,
		"image/avif":         true,
		"application/pdf":    true,
		"application/msword": true,
		"application/vnd.openxmlformats-officedocument.wordprocessingml.document": true,
	}

	if !allowedTypes[contentType] {
		return nil, fmt.Errorf("不支持的文件类型: %s", contentType)
	}

	// 调用通用上传方法（传递 host）
	file, err := s.handleUpload(req, host)
	if err != nil {
		return nil, err
	}

	// 返回简化响应
	return &dto.FileUploadForWebResponse{
		OriginalName: file.OriginalName,
		FileURL:      file.FileURL,
	}, nil
}

// ============ 后台管理服务 ============

// Upload 文件上传
func (s *FileService) Upload(req *upload.Request, host string) (*dto.FileResponse, error) {
	if req.UploadType == "generic" || req.UploadType == "article_attachment" {
		upload.NormalizeAttachment(req.File)
	}
	// 调用通用上传方法（传递 host）
	file, err := s.handleUpload(req, host)
	if err != nil {
		return nil, err
	}

	result := fileResponse(*file)
	return &result, nil
}

func fileResponse(file model.File) dto.FileResponse {
	result := dto.FileResponse{
		ID:           file.ID,
		OriginalName: file.OriginalName,
		FileName:     file.FileName,
		FileSize:     file.FileSize,
		FileType:     file.FileType,
		FileURL:      file.FileURL,
		UploadType:   upload.Type(file.UploadType),
		UserID:       file.UserID,
		Status:       file.Status,
		UploadTime:   utils.NewJSONTime(file.CreatedAt),
	}
	if file.DeletedAt.Valid {
		result.DeletedAt = utils.ToJSONTime(&file.DeletedAt.Time)
		result.ExpiresAt = utils.ToJSONTime(file.ExpiresAt)
	}
	return result
}

// List 获取文件列表
func (s *FileService) List(req *dto.ListFilesRequest) ([]dto.FileResponse, int64, error) {
	offset := (req.Page - 1) * req.PageSize

	files, total, err := s.fileRepo.List(
		offset, req.PageSize,
		req.Keyword, req.FileType,
		req.Status,
		req.UploadType,
		req.MinSize, req.MaxSize,
		req.StartTime, req.EndTime,
		req.Trash,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("获取文件列表失败: %w", err)
	}

	fileResponses := make([]dto.FileResponse, len(files))
	for i, file := range files {
		fileResponses[i] = fileResponse(file)
	}

	return fileResponses, total, nil
}

// Delete 将文件移入回收站，保留原始存储对象和访问地址。
func (s *FileService) Delete(ctx context.Context, id uint) error {
	return s.fileRepo.Delete(ctx, id)
}

func (s *FileService) Restore(ctx context.Context, id uint) error {
	return s.fileRepo.Restore(ctx, id)
}

func (s *FileService) Purge(ctx context.Context, id uint) error {
	// 删除对象后，即使浏览器断开也要完成数据库事务。
	return s.fileRepo.Purge(context.WithoutCancel(ctx), id, false, s.removeFile)
}

func (s *FileService) removeFile(file model.File) error {
	return s.uploadManager.DeleteFile(upload.DeleteTarget{
		FilePath: file.FilePath, StorageType: file.StorageType, FileURL: file.FileURL,
	})
}

// ============ 辅助方法 ============

// handleUpload 处理文件上传
func (s *FileService) handleUpload(req *upload.Request, host string) (*model.File, error) {
	result, err := s.uploadManager.HandleUpload(req, host, s.fileRepo.PathInTrash)
	if err != nil {
		return nil, fmt.Errorf("文件上传失败: %w", err)
	}

	if !result.Success || result.FileInfo == nil {
		return nil, fmt.Errorf("文件上传失败: %s", result.Message)
	}

	// 创建文件记录
	file := s.createFileFromUploadInfo(result.FileInfo)
	// 独立下载附件可能只有站外引用，保留到管理员手动删除。
	if req.SkipSizeValidation && req.UploadType == "generic" && !strings.HasPrefix(file.FileType, "image/") {
		file.Status = 1
	}

	if err := s.fileRepo.Create(file); err != nil {
		_ = s.removeFile(*file)
		return nil, fmt.Errorf("保存记录失败: %w", err)
	}

	return file, nil
}

// createFileFromUploadInfo 从上传信息创建文件模型
func (s *FileService) createFileFromUploadInfo(info *upload.FileInfo) *model.File {
	// 处理 UserID：0 表示匿名上传，转为 nil
	var userID *uint
	if info.UserID > 0 {
		userID = &info.UserID
	}

	return &model.File{
		FileName:     info.FileName,
		OriginalName: info.OriginalName,
		FilePath:     info.FilePath,
		FileSize:     info.FileSize,
		FileType:     info.FileType,
		UploadType:   string(info.UploadType),
		StorageType:  info.StorageType,
		UserID:       userID,
		FileURL:      info.FileURL,
	}
}

type CleanupResult struct {
	Deleted int `json:"deleted"`
	Skipped int `json:"skipped"`
	Failed  int `json:"failed"`
}

// DeleteUnusedFiles 定时纠正误标，把超过 15 天的未引用文件移入回收站。
func (s *FileService) DeleteUnusedFiles() error {
	_, err := s.cleanUnused(context.Background(), false, time.Now().AddDate(0, 0, -15))
	return err
}

func (s *FileService) DeleteUnusedImages(ctx context.Context) (CleanupResult, error) {
	return s.cleanUnused(ctx, true, time.Now())
}

func (s *FileService) cleanUnused(ctx context.Context, imagesOnly bool, before time.Time) (CleanupResult, error) {
	var result CleanupResult
	ids, err := s.fileRepo.UnusedIDs(ctx, imagesOnly)
	if err != nil {
		return result, err
	}
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		deleted, err := s.fileRepo.CleanUnused(ctx, id, before)
		switch {
		case err != nil:
			result.Failed++
			slog.WarnContext(ctx, "清理未使用文件失败", slog.Uint64("id", uint64(id)), slog.Any("err", err))
		case deleted:
			result.Deleted++
		default:
			result.Skipped++
		}
	}
	return result, nil
}

// PurgeExpiredFiles 存储失败的条目留在回收站，下一轮继续重试。
func (s *FileService) PurgeExpiredFiles() error {
	ctx := context.Background()
	ids, err := s.fileRepo.ExpiredIDs(ctx)
	if err != nil {
		return err
	}
	failed := 0
	for _, id := range ids {
		err := s.fileRepo.Purge(ctx, id, true, s.removeFile)
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			failed++
			slog.WarnContext(ctx, "清理回收站文件失败", slog.Uint64("id", uint64(id)), slog.Any("err", err))
		}
	}
	if failed > 0 {
		return fmt.Errorf("有 %d 个回收站文件清理失败", failed)
	}
	return nil
}
