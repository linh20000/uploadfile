package repository

import (
	"context"
	"github.com/linhnq2000/upload-worker/internal/domain"
	"gorm.io/gorm"
)

type PostgresUploadRepository struct {
	db *gorm.DB
}

func NewPostgresUploadRepository(db *gorm.DB) *PostgresUploadRepository {
	return &PostgresUploadRepository{db: db}
}

func (r *PostgresUploadRepository) UpdateStatus(ctx context.Context, id string, status string) error {
	return r.db.WithContext(ctx).Model(&domain.UploadSession{}).Where("id = ?", id).Update("status", status).Error
}

func (r *PostgresUploadRepository) MarkCompleted(ctx context.Context, id string) error {
	return r.db.WithContext(ctx).Model(&domain.UploadSession{}).Where("id = ?", id).Updates(map[string]interface{}{
		"is_completed": true,
		"status":       "completed",
	}).Error
}

func (r *PostgresUploadRepository) UpdateAIMetadata(ctx context.Context, id string, category, summary, risk, fields, compliance string) error {
	return r.db.WithContext(ctx).Model(&domain.UploadSession{}).Where("id = ?", id).Updates(map[string]interface{}{
		"category":          category,
		"ai_summary":        summary,
		"security_risk":     risk,
		"extracted_fields":  fields,
		"compliance_status": compliance,
	}).Error
}
func (r *PostgresUploadRepository) UpdateVideoMetadata(ctx context.Context, id, downloadURL string, fileSize int64) error {
	return r.db.WithContext(ctx).Model(&domain.UploadSession{}).Where("id = ?", id).Updates(map[string]interface{}{
		"download_url": downloadURL,
		"file_size":    fileSize,
	}).Error
}
