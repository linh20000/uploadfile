package domain

import (
	"context"
	"gorm.io/gorm"
)

type UploadSession struct {
	gorm.Model
	ID          string `gorm:"primaryKey"`
	FileName    string
	FileSize    int64
	FileHash    string
	ChunkSize   int
	TotalChunks int
	FilePath    string
	IsCompleted bool `gorm:"default:false"`
	Status           string `gorm:"default:'pending'"` // pending, finalizing, completed, failed
	Category         string
	AISummary        string `gorm:"type:text"`
	SecurityRisk     string // Low, Medium, High
	ExtractedFields  string `gorm:"type:jsonb;default:'{}'"`
	ComplianceStatus string // Pass, Fail, Warning
	SourceURL        string `gorm:"type:text"`
	DownloadURL      string `gorm:"type:text"`
}

type IUploadRepository interface {
	Create(ctx context.Context, session *UploadSession) error
	GetByID(ctx context.Context, id string) (*UploadSession, error)
	UpdateStatus(ctx context.Context, id string, status string) error
	MarkCompleted(ctx context.Context, id string) error
	UpdateAIMetadata(ctx context.Context, id string, category, summary, risk, fields, compliance string) error
}

type IStateRepository interface {
	SetBit(ctx context.Context, key string, offset int64, value int) error
	GetBit(ctx context.Context, key string, offset int64) (int, error)
	BitCount(ctx context.Context, key string) (int64, error)
	GetCompletedChunks(ctx context.Context, key string, total int) ([]int, error)
	Enqueue(ctx context.Context, queue string, payload string) error
	Subscribe(ctx context.Context, channel string) (<-chan string, error)
	Publish(ctx context.Context, channel string, message string) error
}

type IStorageRepository interface {
	WriteAt(ctx context.Context, path string, data []byte, offset int64) error
	CreateEmptyFile(ctx context.Context, path string, size int64) error
	PushToRemote(ctx context.Context, localPath, objectName string) error
}
