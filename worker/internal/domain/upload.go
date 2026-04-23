package domain

type UploadSession struct {
	ID               string `gorm:"primaryKey"`
	FileName         string
	FileHash         string
	FileSize         int64
	TotalChunks      int
	FilePath         string
	IsCompleted      bool   `gorm:"default:false"`
	Status           string `gorm:"default:'pending'"`
	Category         string
	AISummary        string `gorm:"type:text"`
	SecurityRisk     string
	ExtractedFields  string `gorm:"type:jsonb;default:'{}'"`
	ComplianceStatus string
	SourceURL        string `gorm:"type:text"`
	DownloadURL      string `gorm:"type:text"`
}
