package api

import (
	"bufio"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/linhnq2000/upload-backend/internal/domain"
	"github.com/linhnq2000/upload-backend/internal/service"
)

type UploadHandler struct {
	service       *service.UploadService
	uDir          string
	maxFileSizeGB int
}

func NewUploadHandler(service *service.UploadService, uDir string, maxFileSizeGB int) *UploadHandler {
	return &UploadHandler{
		service:       service,
		uDir:          uDir,
		maxFileSizeGB: maxFileSizeGB,
	}
}

func (h *UploadHandler) HandleHandshake(c *fiber.Ctx) error {
	type Request struct {
		FileName  string `json:"fileName"`
		FileSize  int64  `json:"fileSize"`
		FileHash  string `json:"fileHash"`
		ChunkSize int    `json:"chunkSize"`
	}

	var req Request
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "Invalid request"})
	}

	// Max File Size Check
	maxBytes := int64(h.maxFileSizeGB) * 1024 * 1024 * 1024
	if h.maxFileSizeGB > 0 && req.FileSize > maxBytes {
		return c.Status(400).JSON(fiber.Map{
			"error": fmt.Sprintf("File too large. Max allowed: %d GB", h.maxFileSizeGB),
		})
	}

	sessionID := uuid.New().String()
	totalChunks := int((req.FileSize + int64(req.ChunkSize) - 1) / int64(req.ChunkSize))
	filePath := fmt.Sprintf("%s/%s", h.uDir, sessionID)

	session := &domain.UploadSession{
		ID:          sessionID,
		FileName:    req.FileName,
		FileSize:    req.FileSize,
		FileHash:    req.FileHash,
		ChunkSize:   req.ChunkSize,
		TotalChunks: totalChunks,
		FilePath:    filePath,
	}

	if err := h.service.Handshake(c.Context(), session); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}

	return c.JSON(fiber.Map{"uploadId": sessionID})
}

func (h *UploadHandler) HandleUpload(c *fiber.Ctx) error {
	sessionID := c.Params("id")
	contentRange := c.Get("Content-Range")

	if contentRange == "" {
		return c.Status(400).JSON(fiber.Map{"error": "Missing Content-Range header"})
	}

	parts := strings.Split(strings.TrimPrefix(contentRange, "bytes "), "/")
	if len(parts) != 2 {
		return c.Status(400).JSON(fiber.Map{"error": "Invalid Content-Range format"})
	}
	rangeParts := strings.Split(parts[0], "-")
	start, _ := strconv.ParseInt(rangeParts[0], 10, 64)

	if err := h.service.UploadChunk(c.Context(), sessionID, c.Body(), start); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}

	return c.SendStatus(200)
}

func (h *UploadHandler) HandleStatus(c *fiber.Ctx) error {
	sessionID := c.Params("id")
	status, err := h.service.GetStatus(c.Context(), sessionID)
	if err != nil {
		return c.Status(404).JSON(fiber.Map{"error": "Session not found"})
	}

	return c.JSON(status)
}

func (h *UploadHandler) HandleFinalize(c *fiber.Ctx) error {
	sessionID := c.Params("id")
	if err := h.service.Finalize(c.Context(), sessionID); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": err.Error()})
	}

	return c.JSON(fiber.Map{"status": "finalizing"})
}

func (h *UploadHandler) HandleVideoDownload(c *fiber.Ctx) error {
	type Request struct {
		URL        string `json:"url"`
		Format     string `json:"format"`
		Quality    string `json:"quality"`
		StartTime  string `json:"startTime"`
		EndTime    string `json:"endTime"`
		Subtitles  bool   `json:"subtitles"`
	}
	var req Request
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "Invalid request"})
	}

	// Default to mp4 if not specified
	if req.Format == "" {
		req.Format = "mp4"
	}

	username, _ := c.Locals("username").(string)
	sessionID, err := h.service.CreateVideoTask(c.Context(), req.URL, req.Format, req.Quality, username, req.StartTime, req.EndTime, req.Subtitles)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}

	return c.JSON(fiber.Map{"uploadId": sessionID})
}

func (h *UploadHandler) HandleStatusStream(c *fiber.Ctx) error {
	sessionID := c.Params("id")
	
	c.Set("Content-Type", "text/event-stream")
	c.Set("Cache-Control", "no-cache")
	c.Set("Connection", "keep-alive")
	c.Set("Transfer-Encoding", "chunked")

	ctx := c.Context()
	updates, err := h.service.SubscribeToUpdates(ctx)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}

	c.Context().SetBodyStreamWriter(func(w *bufio.Writer) {
		// Initial status
		status, _ := h.service.GetStatus(ctx, sessionID)
		data, _ := json.Marshal(status)
		fmt.Fprintf(w, "data: %s\n\n", string(data))
		w.Flush()

		for {
			select {
			case <-ctx.Done():
				return
			case id := <-updates:
				if id == sessionID {
					status, _ := h.service.GetStatus(ctx, sessionID)
					data, _ := json.Marshal(status)
					fmt.Fprintf(w, "data: %s\n\n", string(data))
					w.Flush()
					
					// If completed, we can close the stream
					if status["is_completed"] == true {
						return
					}
				}
			case <-time.After(30 * time.Second):
				// Keep-alive ping
				fmt.Fprintf(w, ": ping\n\n")
				w.Flush()
			}
		}
	})

	return nil
}
