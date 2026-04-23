package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"
	"github.com/linhnq2000/upload-backend/internal/domain"
	"github.com/linhnq2000/upload-backend/pkg/resilience"
)

type UploadService struct {
	repo    domain.IUploadRepository
	state   domain.IStateRepository
	storage domain.IStorageRepository
	s3CB    *resilience.CircuitBreaker
}

func NewUploadService(repo domain.IUploadRepository, state domain.IStateRepository, storage domain.IStorageRepository) *UploadService {
	return &UploadService{
		repo:    repo,
		state:   state,
		storage: storage,
		s3CB:    resilience.NewCircuitBreaker(3, 30*time.Second),
	}
}

func (s *UploadService) Handshake(ctx context.Context, session *domain.UploadSession) error {
	session.ExtractedFields = "{}"
	if err := s.storage.CreateEmptyFile(ctx, session.FilePath, session.FileSize); err != nil {
		return fmt.Errorf("failed to create file on storage: %w", err)
	}

	if err := s.repo.Create(ctx, session); err != nil {
		return fmt.Errorf("failed to create session record: %w", err)
	}

	return nil
}

func (s *UploadService) UploadChunk(ctx context.Context, sessionID string, data []byte, offset int64) error {
	session, err := s.repo.GetByID(ctx, sessionID)
	if err != nil {
		return err
	}

	if err := s.storage.WriteAt(ctx, session.FilePath, data, offset); err != nil {
		return err
	}

	chunkIndex := offset / int64(session.ChunkSize)
	return s.state.SetBit(ctx, fmt.Sprintf("upload:%s:bitset", sessionID), chunkIndex, 1)
}

func (s *UploadService) GetStatus(ctx context.Context, sessionID string) (map[string]interface{}, error) {
	session, err := s.repo.GetByID(ctx, sessionID)
	if err != nil {
		return nil, err
	}

	completed, err := s.state.GetCompletedChunks(ctx, fmt.Sprintf("upload:%s:bitset", sessionID), session.TotalChunks)
	if err != nil {
		return nil, err
	}

	return map[string]interface{}{
		"status":            session.Status,
		"completed":         completed,
		"total":             session.TotalChunks,
		"category":          session.Category,
		"ai_summary":        session.AISummary,
		"security_risk":     session.SecurityRisk,
		"extracted_fields":  session.ExtractedFields,
		"compliance_status": session.ComplianceStatus,
		"is_completed":      session.IsCompleted,
		"source_url":        session.SourceURL,
		"download_url":      session.DownloadURL,
	}, nil
}

// Finalize implements the Saga pattern for finishing an upload.
func (s *UploadService) Finalize(ctx context.Context, sessionID string) error {
	session, err := s.repo.GetByID(ctx, sessionID)
	if err != nil {
		return err
	}

	bitsetKey := fmt.Sprintf("upload:%s:bitset", sessionID)
	count, err := s.state.BitCount(ctx, bitsetKey)
	if err != nil {
		return err
	}

	if int(count) < session.TotalChunks {
		return fmt.Errorf("incomplete file: received %d/%d chunks", count, session.TotalChunks)
	}

	// Step 1: Update status to Finalizing
	s.repo.UpdateStatus(ctx, sessionID, "finalizing")

	// Step 2: Update status to Processing
	s.repo.UpdateStatus(ctx, sessionID, "processing")

	// Step 3: Enqueue for Worker (Async processing)
	msg := map[string]string{
		"id":       sessionID,
		"filename": session.FileName,
	}
	jsonData, _ := json.Marshal(msg)
	if err := s.state.Enqueue(ctx, "upload_queue", string(jsonData)); err != nil {
		log.Printf("Failed to enqueue event: %v", err)
		return err
	}

	return nil
}
func (s *UploadService) CreateVideoTask(ctx context.Context, url, format, quality, username, startTime, endTime string, subtitles bool) (string, error) {
	sessionID := "vid_" + time.Now().Format("20060102150405")
	fileName := "Video Download (" + format + ")"
	session := &domain.UploadSession{
		ID:          sessionID,
		FileName:    fileName,
		Status:      "pending_download",
		SourceURL:   url,
		IsCompleted: false,
	}

	if err := s.repo.Create(ctx, session); err != nil {
		return "", err
	}

	// Enqueue for worker
	msg := map[string]interface{}{
		"id":         sessionID,
		"url":        url,
		"type":       "video_download",
		"format":     format,
		"quality":    quality,
		"username":   username,
		"start_time": startTime,
		"end_time":   endTime,
		"subtitles":  subtitles,
	}
	jsonData, _ := json.Marshal(msg)
	if err := s.state.Enqueue(ctx, "upload_queue", string(jsonData)); err != nil {
		return "", err
	}

	return sessionID, nil
}
func (s *UploadService) SubscribeToUpdates(ctx context.Context) (<-chan string, error) {
	return s.state.Subscribe(ctx, "status_updates")
}
