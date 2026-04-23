package main

import (
	"context"
	"encoding/json"
	"log"
	"os"

	"github.com/linhnq2000/upload-worker/internal/repository"
	"github.com/linhnq2000/upload-worker/internal/service"
	"github.com/redis/go-redis/v9"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type workerEvent struct {
	ID        string `json:"id"`
	FileName  string `json:"filename"`
	Type      string `json:"type"`
	URL       string `json:"url"`
	Format    string `json:"format"`
	Quality   string `json:"quality"`
	Username  string `json:"username"`
	StartTime string `json:"start_time"`
	EndTime   string `json:"end_time"`
	Subtitles bool   `json:"subtitles"`
}

func main() {
	uDir := os.Getenv("UPLOAD_DIR")
	if uDir == "" {
		uDir = "./uploads"
	}

	rdb := redis.NewClient(&redis.Options{
		Addr: os.Getenv("REDIS_URL"),
	})

	broker := repository.NewRedisBroker(rdb)

	s3Endpoint := os.Getenv("S3_ENDPOINT")
	s3AccessKey := os.Getenv("S3_ACCESS_KEY")
	s3SecretKey := os.Getenv("S3_SECRET_KEY")
	s3Bucket := os.Getenv("S3_BUCKET")
	if s3Bucket == "" {
		s3Bucket = "uploads"
	}

	// Database
	dsn := os.Getenv("DB_URL")
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	uploadRepo := repository.NewPostgresUploadRepository(db)

	llm := service.NewLLMService()
	processor, err := service.NewFileProcessor(uDir, s3Endpoint, s3AccessKey, s3SecretKey, s3Bucket, llm, uploadRepo, broker)
	if err != nil {
		log.Fatalf("Failed to initialize processor: %v", err)
	}

	ctx := context.Background()
	processor.StartCleanupTask(ctx) // Start the 6-hour interval cleanup task

	events, err := broker.Listen(ctx, "upload_queue")
	if err != nil {
		log.Fatalf("Failed to listen on queue: %v", err)
	}

	log.Println("Worker started, waiting for events...")

	for rawMsg := range events {
		var event workerEvent
		if err := json.Unmarshal([]byte(rawMsg), &event); err != nil {
			log.Printf("Failed to parse event '%s': %v", rawMsg, err)
			continue
		}

		if event.Type == "video_download" {
			log.Printf("Video Download session: %s (User: %s, URL: %s, Format: %s, Quality: %s, Subtitles: %v, Range: %s-%s)", 
				event.ID, event.Username, event.URL, event.Format, event.Quality, event.Subtitles, event.StartTime, event.EndTime)
			go func(e workerEvent) {
				if err := processor.ProcessVideoDownload(ctx, e.ID, e.URL, e.Format, e.Quality, e.Username, e.StartTime, e.EndTime, e.Subtitles); err != nil {
					log.Printf("Video process error for %s: %v", e.ID, err)
				}
			}(event)
		} else {
			log.Printf("Processing upload session: %s (File: %s)", event.ID, event.FileName)
			go func(e workerEvent) {
				if err := processor.Process(ctx, e.ID, e.FileName); err != nil {
					log.Printf("Process error for %s: %v", e.ID, err)
				}
			}(event)
		}
	}
}
