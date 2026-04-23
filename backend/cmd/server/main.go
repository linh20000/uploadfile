package main

import (
	"log"
	"os"
	"strconv"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/linhnq2000/upload-backend/internal/api"
	"github.com/linhnq2000/upload-backend/internal/domain"
	"github.com/linhnq2000/upload-backend/internal/repository"
	"github.com/linhnq2000/upload-backend/internal/service"
	"github.com/redis/go-redis/v9"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func main() {
	uDir := os.Getenv("UPLOAD_DIR")
	if uDir == "" {
		uDir = "./uploads"
	}
	os.MkdirAll(uDir, 0755)

	maxFileSizeGB, _ := strconv.Atoi(os.Getenv("MAX_FILE_SIZE_GB"))
	if maxFileSizeGB == 0 {
		maxFileSizeGB = 5 // Default to 5GB if not set
	}

	// Dependency Injection
	db := initDB()
	rdb := initRedis()
	
	// Repositories
	uploadRepo := repository.NewPostgresUploadRepository(db)
	userRepo := repository.NewPostgresUserRepository(db)
	stateRepo := repository.NewRedisStateRepository(rdb)
	
	s3Endpoint := os.Getenv("S3_ENDPOINT")
	s3AccessKey := os.Getenv("S3_ACCESS_KEY")
	s3SecretKey := os.Getenv("S3_SECRET_KEY")
	s3Bucket := os.Getenv("S3_BUCKET")
	if s3Bucket == "" {
		s3Bucket = "uploads"
	}

	storageRepo, err := repository.NewStorageRepository(s3Endpoint, s3AccessKey, s3SecretKey, s3Bucket)
	if err != nil {
		log.Fatalf("Failed to initialize storage: %v", err)
	}

	// Services
	uploadService := service.NewUploadService(uploadRepo, stateRepo, storageRepo)
	authService := service.NewAuthService(userRepo)

	// Handlers
	uploadHandler := api.NewUploadHandler(uploadService, uDir, maxFileSizeGB)
	authHandler := api.NewAuthHandler(authService)

	// Setup Fiber
	app := fiber.New(fiber.Config{
		BodyLimit: 100 * 1024 * 1024,
	})
	app.Use(cors.New())
	app.Get("/health", func(c *fiber.Ctx) error { return c.SendString("OK") })

	// Public Routes
	app.Post("/api/login", authHandler.HandleLogin)
	app.Post("/api/register", authHandler.HandleRegister)
	app.Post("/api/refresh", authHandler.HandleRefresh)

	// Protected Upload Routes
	apiGroup := app.Group("/api", api.JWTMiddleware(authService))
	apiGroup.Post("/handshake", uploadHandler.HandleHandshake)
	apiGroup.Put("/upload/:id", uploadHandler.HandleUpload)
	apiGroup.Get("/status/:id", uploadHandler.HandleStatus)
	apiGroup.Get("/status-stream/:id", uploadHandler.HandleStatusStream)
	apiGroup.Post("/finalize/:id", uploadHandler.HandleFinalize)
	apiGroup.Post("/video-download", uploadHandler.HandleVideoDownload)

	// Admin Only Example
	// apiGroup.Delete("/file/:id", api.AdminOnly, ...)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	log.Fatal(app.Listen(":" + port))
}

func initDB() *gorm.DB {
	dsn := os.Getenv("DB_URL")
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	db.AutoMigrate(&domain.UploadSession{}, &domain.User{})
	return db
}

func initRedis() *redis.Client {
	return redis.NewClient(&redis.Options{
		Addr: os.Getenv("REDIS_URL"),
	})
}
