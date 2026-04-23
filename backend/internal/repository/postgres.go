package repository

import (
	"context"
	"github.com/linhnq2000/upload-backend/internal/domain"
	"gorm.io/gorm"
)

type PostgresUploadRepository struct {
	db *gorm.DB
}

func NewPostgresUploadRepository(db *gorm.DB) *PostgresUploadRepository {
	return &PostgresUploadRepository{db: db}
}

func (r *PostgresUploadRepository) Create(ctx context.Context, session *domain.UploadSession) error {
	return r.db.WithContext(ctx).Create(session).Error
}

func (r *PostgresUploadRepository) GetByID(ctx context.Context, id string) (*domain.UploadSession, error) {
	var session domain.UploadSession
	if err := r.db.WithContext(ctx).First(&session, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return &session, nil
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
