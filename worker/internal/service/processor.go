package service

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/linhnq2000/upload-worker/internal/repository"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

type AIAnalysis struct {
	Category         string            `json:"category"`
	Summary          string            `json:"summary"`
	SecurityRisk     string            `json:"security_risk"`
	SecurityReason   string            `json:"security_reason"`
	ExtractedFields  map[string]string `json:"extracted_fields"`
	ComplianceStatus string            `json:"compliance_status"`
	ComplianceReason string            `json:"compliance_reason"`
	Keywords         []string          `json:"keywords"`
}

type FileProcessor struct {
	uDir   string
	s3Cli  *minio.Client
	bucket string
	llm    *LLMService
	repo   *repository.PostgresUploadRepository
	broker *repository.RedisBroker
}

func NewFileProcessor(uDir, s3Endpoint, s3AccessKey, s3SecretKey, s3Bucket string, llm *LLMService, repo *repository.PostgresUploadRepository, broker *repository.RedisBroker) (*FileProcessor, error) {
	s3Endpoint = strings.TrimPrefix(s3Endpoint, "http://")
	s3Endpoint = strings.TrimPrefix(s3Endpoint, "https://")

	minioClient, err := minio.New(s3Endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(s3AccessKey, s3SecretKey, ""),
		Secure: false,
	})
	if err != nil {
		return nil, err
	}

	return &FileProcessor{
		uDir:   uDir,
		s3Cli:  minioClient,
		bucket: s3Bucket,
		llm:    llm,
		repo:   repo,
		broker: broker,
	}, nil
}

func (p *FileProcessor) StartCleanupTask(ctx context.Context) {
	ticker := time.NewTicker(6 * time.Hour)
	go func() {
		for {
			select {
			case <-ticker.C:
				p.cleanupOldFiles(ctx)
			case <-ctx.Done():
				return
			}
		}
	}()
}

func (p *FileProcessor) cleanupOldFiles(ctx context.Context) {
	log.Println("🧹 Starting scheduled S3 cleanup...")
	
	// List objects in the bucket
	objectCh := p.s3Cli.ListObjects(ctx, p.bucket, minio.ListObjectsOptions{
		Recursive: true,
	})

	for object := range objectCh {
		if object.Err != nil {
			log.Printf("Error listing object: %v", object.Err)
			continue
		}

		// Delete files older than 48 hours
		if time.Since(object.LastModified) > 48*time.Hour {
			log.Printf("🗑 Deleting expired object: %s (Age: %v)", object.Key, time.Since(object.LastModified))
			err := p.s3Cli.RemoveObject(ctx, p.bucket, object.Key, minio.RemoveObjectOptions{})
			if err != nil {
				log.Printf("Failed to delete %s: %v", object.Key, err)
			}
		}
	}
}

func (p *FileProcessor) Process(ctx context.Context, sessionID, fileName string) error {
	filePath := fmt.Sprintf("%s/%s", p.uDir, sessionID)

	// Step 1: Ensure file is local
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		log.Printf("File %s not found locally, downloading %s from S3...", sessionID, fileName)
		if err := p.s3Cli.FGetObject(ctx, p.bucket, fileName, filePath, minio.GetObjectOptions{}); err != nil {
			msg := fmt.Sprintf("❌ Error: File not found and S3 pull failed for session: %s (File: %s)", sessionID, fileName)
			p.sendTelegramNotification(msg)
			return err
		}
	}

	// Step 2: Push to S3 (Offloaded from Master)
	log.Printf("Pushing %s to S3...", fileName)
	if _, err := p.s3Cli.FPutObject(ctx, p.bucket, fileName, filePath, minio.PutObjectOptions{}); err != nil {
		msg := fmt.Sprintf("❌ Error pushing to S3 (Session: %s): %v", sessionID, err)
		p.sendTelegramNotification(msg)
		return err
	}

	// Step 3: Calculate Hash
	hash, err := p.calculateHash(filePath)
	if err != nil {
		msg := fmt.Sprintf("❌ Error processing file hash (Session: %s): %v", sessionID, err)
		p.sendTelegramNotification(msg)
		return err
	}

	// Step 3: LLM Analysis
	var preview string
	if p.isTextFile(fileName) {
		preview = p.getFilePreview(filePath)
	}

	analysisRaw, err := p.llm.AnalyzeFile(ctx, fileName, preview)
	var ai AIAnalysis
	if err == nil {
		// Clean the response: remove markdown code blocks if present
		cleanedJSON := strings.TrimSpace(analysisRaw)
		cleanedJSON = strings.TrimPrefix(cleanedJSON, "```json")
		cleanedJSON = strings.TrimPrefix(cleanedJSON, "```")
		cleanedJSON = strings.TrimSuffix(cleanedJSON, "```")
		cleanedJSON = strings.TrimSpace(cleanedJSON)

		if err := json.Unmarshal([]byte(cleanedJSON), &ai); err != nil {
			log.Printf("ERROR: Failed to unmarshal LLM response for %s: %v. Raw: %s", fileName, err, analysisRaw)
		}
	} else {
		log.Printf("ERROR: LLM Analysis failed for %s: %v", fileName, err)
	}

	// Update DB with AI findings
	fieldsJSON, _ := json.Marshal(ai.ExtractedFields)
	p.repo.UpdateAIMetadata(ctx, sessionID, ai.Category, ai.Summary, ai.SecurityRisk, string(fieldsJSON), ai.ComplianceStatus)
	p.repo.MarkCompleted(ctx, sessionID)
	p.broker.Publish(ctx, "status_updates", sessionID)

	// Step 4: Notify with Rich Report
	riskEmoji := "🟢"
	if ai.SecurityRisk == "High" {
		riskEmoji = "🔴"
	} else if ai.SecurityRisk == "Medium" {
		riskEmoji = "🟡"
	}

	compEmoji := "✅"
	if ai.ComplianceStatus == "Fail" {
		compEmoji = "❌"
	} else if ai.ComplianceStatus == "Warning" {
		compEmoji = "⚠️"
	}

	msg := fmt.Sprintf(
		"📊 <b>BÁO CÁO PHÂN TÍCH TÀI LIỆU</b>\n\n"+
			"📄 <b>File:</b> %s\n"+
			"🔑 <b>Hash:</b> %s\n"+
			"🗂 <b>Loại:</b> %s\n"+
			"📝 <b>Tóm tắt:</b> %s\n\n"+
			"%s <b>Bảo mật:</b> %s (%s)\n"+
			"%s <b>Tuân thủ:</b> %s (%s)\n\n"+
			"🔍 <b>Dữ liệu trích xuất:</b>\n",
		fileName, hash, ai.Category, ai.Summary,
		riskEmoji, ai.SecurityRisk, ai.SecurityReason,
		compEmoji, ai.ComplianceStatus, ai.ComplianceReason,
	)

	for k, v := range ai.ExtractedFields {
		msg += fmt.Sprintf("- %s: %s\n", k, v)
	}

	if len(ai.Keywords) > 0 {
		msg += fmt.Sprintf("\n🏷 <b>Keywords:</b> %s", strings.Join(ai.Keywords, ", "))
	}

	log.Printf("Analysis complete for %s", fileName)
	p.sendTelegramNotification(msg)

	return nil
}

func (p *FileProcessor) updateStatusAndNotify(ctx context.Context, sessionID, status string) {
	p.repo.UpdateStatus(ctx, sessionID, status)
	p.broker.Publish(ctx, "status_updates", sessionID)
}

func (p *FileProcessor) ProcessVideoDownload(ctx context.Context, sessionID, videoURL, format, quality, username, startTime, endTime string, subtitles bool) error {
	folder := "video"
	ext := "mp4"
	if format == "mp3" {
		folder = "audio"
		ext = "mp3"
	} else if format == "m4a" {
		folder = "audio"
		ext = "m4a"
	}

	// Use username if provided, otherwise default to "anonymous"
	userFolder := username
	if userFolder == "" {
		userFolder = "anonymous"
	}

	// 1. Identify Source from URL
	source := "generic"
	sourceArgs := []string{}
	parsedURL, err := url.Parse(videoURL)
	if err == nil {
		host := strings.ToLower(parsedURL.Host)
		if strings.Contains(host, "youtube") || strings.Contains(host, "youtu.be") {
			source = "youtube"
		} else if strings.Contains(host, "tiktok") {
			source = "tiktok"
		} else if strings.Contains(host, "facebook") || strings.Contains(host, "fb.watch") {
			source = "facebook"
		} else if strings.Contains(host, "instagram") {
			source = "instagram"
		} else if strings.Contains(host, "twitter") || strings.Contains(host, "x.com") {
			source = "twitter"
		} else if strings.Contains(host, "threads.net") {
			source = "threads"
		} else if strings.Contains(host, "pinterest") {
			source = "pinterest"
		}
	}

	// Trimming support using yt-dlp --download-sections
	if startTime != "" || endTime != "" {
		start := "0"
		if startTime != "" {
			start = startTime
		}
		end := "inf"
		if endTime != "" {
			end = endTime
		}
		// Format example: *00:01:00-00:02:00 or *60-120
		section := fmt.Sprintf("*%s-%s", start, end)
		sourceArgs = append(sourceArgs, "--download-sections", section)
	}

	// 2. Source-Specific Pre-processing & Optimized Arguments
	switch source {
	case "tiktok":
		if strings.Contains(videoURL, "/photo/") {
			log.Printf("[%s] TikTok Slideshow detected, rewriting to video URL", sessionID)
			videoURL = strings.Replace(videoURL, "/photo/", "/video/", 1)
		}
		// TikTok likes these headers
		sourceArgs = append(sourceArgs, "--add-header", "Referer:https://www.tiktok.com/")
	case "youtube":
		// Force IPv4 for YouTube to avoid common IPv6 rate limits
		sourceArgs = append(sourceArgs, "--force-ipv4")
	case "facebook", "instagram", "threads":
		// Meta platforms often require a consistent Referer
		sourceArgs = append(sourceArgs, "--add-header", "Referer:https://www.facebook.com/")
		// Use cookies from browser if available (optional/future)
	case "twitter":
		// X/Twitter often needs specific help with formats
	}

	// Quality mapping
	if quality != "" && format == "mp4" {
		switch quality {
		case "360":
			sourceArgs = append(sourceArgs, "-f", "bestvideo[height<=360]+bestaudio/best[height<=360]")
		case "720":
			sourceArgs = append(sourceArgs, "-f", "bestvideo[height<=720]+bestaudio/best[height<=720]")
		case "1080":
			sourceArgs = append(sourceArgs, "-f", "bestvideo[height<=1080]+bestaudio/best[height<=1080]")
		}
	}

	log.Printf("[%s] Dispatching task to %s extractor", sessionID, strings.ToUpper(source))

	objectName := fmt.Sprintf("%s/%s/%s_%s.%s", userFolder, folder, source, sessionID, ext)
	p.updateStatusAndNotify(ctx, sessionID, fmt.Sprintf("📡 [%s] Streaming %s to S3...", strings.ToUpper(source), strings.ToUpper(ext)))

	// Create a pipe to bridge yt-dlp stdout to MinIO stdin
	pr, pw := io.Pipe()

	args := []string{
		"--no-check-certificates",
		"--geo-bypass",
		"--buffer-size", "16K",
		"--js-runtimes", "quickjs:qjs",
		"--remote-components", "ejs:github",
		"--user-agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36",
		"--downloader", "aria2c",
		"--downloader-args", "aria2c:-x 4 -s 4 -k 1M",
		"--extractor-args", "tiktok:api_hostname=api.tiktokv.com;app_name=musical_ly;version_code=300103",
	}

	tempFile := ""
	isAudio := format == "mp3" || format == "m4a"

	if isAudio {
		// Audio needs metadata embedding, which requires a seekable file (not a pipe)
		tempFile = fmt.Sprintf("/tmp/%s.%s", sessionID, ext)
		args = append(args, "-o", tempFile, "--embed-metadata", "--embed-thumbnail")
	} else {
		// Video continues to use diskless streaming
		args = append(args, "-o", "-")
	}

	if subtitles && !isAudio {
		args = append(args, "--write-subs", "--write-auto-subs", "--embed-subs", "--sub-format", "srt", "--sub-langs", "all")
	}

	// Add source-specific args
	args = append(args, sourceArgs...)

	if format == "mp3" {
		args = append(args, "-x", "--audio-format", "mp3", "--audio-quality", "5")
	} else if format == "m4a" {
		args = append(args, "-f", "bestaudio[ext=m4a]/bestaudio", "-x", "--audio-format", "m4a")
	} else {
		args = append(args, "-f", "best[ext=mp4]/best")
	}

	args = append(args, videoURL)
	cmd := exec.CommandContext(ctx, "yt-dlp", args...)

	// Capture errors
	stderr, _ := cmd.StderrPipe()

	if !isAudio {
		cmd.Stdout = pw
	}
	
	p.updateStatusAndNotify(ctx, sessionID, "🔍 Analyzing Video Info...")

	// Get video metadata first for AI context
	infoCmd := exec.CommandContext(ctx, "yt-dlp", "--dump-json", "--no-playlist", videoURL)
	infoData, _ := infoCmd.Output()
	var videoInfo map[string]interface{}
	json.Unmarshal(infoData, &videoInfo)

	title, _ := videoInfo["title"].(string)
	description, _ := videoInfo["description"].(string)
	
	if title != "" {
		p.updateStatusAndNotify(ctx, sessionID, fmt.Sprintf("📺 Processing: %s", title))
	}

	// Start yt-dlp download
	if err := cmd.Start(); err != nil {
		p.updateStatusAndNotify(ctx, sessionID, "❌ Failed to start stream")
		return err
	}

	// Channel to capture errors from goroutines
	errChan := make(chan error, 2)

	// Goroutine 1: Monitor stderr and logs
	go func() {
		scanner := bufio.NewScanner(stderr)
		for scanner.Scan() {
			line := scanner.Text()
			log.Printf("[yt-dlp-stream] %s", line)

			// Parse progress percentage: "[download]  12.3% of ..."
			if strings.Contains(line, "[download]") && strings.Contains(line, "%") {
				parts := strings.Fields(line)
				for _, pPart := range parts {
					if strings.HasSuffix(pPart, "%") {
						p.updateStatusAndNotify(ctx, sessionID, fmt.Sprintf("📡 [%s] Progress: %s", strings.ToUpper(source), pPart))
						break
					}
				}
			}
		}
	}()

	// Goroutine 2: Run command and close pipe
	go func() {
		err := cmd.Wait()
		pw.CloseWithError(err)
		if err != nil {
			errChan <- fmt.Errorf("yt-dlp stream error: %v", err)
		}
	}()

	// Goroutine 3: Upload to S3
	go func() {
		contentType := "video/mp4"
		if format == "mp3" {
			contentType = "audio/mpeg"
		} else if format == "m4a" {
			contentType = "audio/mp4"
		}

		if isAudio {
			// Wait for cmd.Wait() in Goroutine 2 to finish before uploading
			// Actually, let's just wait for the pipe to close or use a synchronization mechanism.
			// Better: Goroutine 2 will close pw, and pr will reach EOF. 
			// But for isAudio, pr is NOT being used.
			
			// We'll wait until cmd.Wait() is done. I'll use a local channel for that.
			return 
		}
		
		_, err := p.s3Cli.PutObject(ctx, p.bucket, objectName, pr, -1, minio.PutObjectOptions{
			ContentType: contentType,
			PartSize:    10 * 1024 * 1024,
		})
		if err != nil {
			errChan <- fmt.Errorf("s3 upload error: %v", err)
		}
		errChan <- nil
	}()

	// Wait for processing or fail
	if isAudio {
		err := cmd.Wait()
		if err != nil {
			p.updateStatusAndNotify(ctx, sessionID, "❌ Metadata embedding failed")
			return err
		}
		
		// Upload the finished file
		p.updateStatusAndNotify(ctx, sessionID, "📤 Uploading with Metadata...")
		contentType := "audio/mpeg"
		if format == "m4a" {
			contentType = "audio/mp4"
		}
		
		_, err = p.s3Cli.FPutObject(ctx, p.bucket, objectName, tempFile, minio.PutObjectOptions{
			ContentType: contentType,
		})
		
		// Cleanup
		os.Remove(tempFile)
		
		if err != nil {
			return err
		}
	} else {
		select {
		case err := <-errChan:
			if err != nil {
				p.updateStatusAndNotify(ctx, sessionID, "❌ Stream failed")
				return err
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	// Generate Secure Presigned Download URL (valid for 24 hours)
	// Force 'attachment' to trigger browser download dialog
	expiry := time.Second * 24 * 60 * 60
	reqParams := make(url.Values)
	reqParams.Set("response-content-disposition", "attachment")
	
	presignedURL, err := p.s3Cli.PresignedGetObject(ctx, p.bucket, objectName, expiry, reqParams)
	if err != nil {
		p.updateStatusAndNotify(ctx, sessionID, "❌ Failed to generate download link")
		return fmt.Errorf("failed to generate presigned url: %v", err)
	}
	
	// Map internal Docker host to localhost for external access
	downloadURL := strings.Replace(presignedURL.String(), "host.docker.internal", "localhost", 1)
	
	// Update database
	p.repo.UpdateVideoMetadata(ctx, sessionID, downloadURL, 0) // Size unknown in stream mode
	p.repo.MarkCompleted(ctx, sessionID)
	p.broker.Publish(ctx, "status_updates", sessionID)

	p.updateStatusAndNotify(ctx, sessionID, "✅ Video Ready!")

	// AI Analysis for Video (using Metadata)
	p.updateStatusAndNotify(ctx, sessionID, "🤖 AI Summarizing Video...")
	videoContext := fmt.Sprintf("Title: %s\n\nDescription: %s", title, description)
	analysisRaw, err := p.llm.AnalyzeFile(ctx, title, videoContext)
	if err == nil {
		var ai AIAnalysis
		cleanedJSON := strings.TrimSpace(analysisRaw)
		cleanedJSON = strings.TrimPrefix(cleanedJSON, "```json")
		cleanedJSON = strings.TrimPrefix(cleanedJSON, "```")
		cleanedJSON = strings.TrimSuffix(cleanedJSON, "```")
		cleanedJSON = strings.TrimSpace(cleanedJSON)

		if err := json.Unmarshal([]byte(cleanedJSON), &ai); err == nil {
			fieldsJSON, _ := json.Marshal(ai.ExtractedFields)
			p.repo.UpdateAIMetadata(ctx, sessionID, ai.Category, ai.Summary, ai.SecurityRisk, string(fieldsJSON), ai.ComplianceStatus)
		}
	}

	msg := fmt.Sprintf("✅ *Video Ready and Analyzed*\n\n<b>Title:</b> %s\n\nDownload Link:\n%s", title, downloadURL)
	p.sendTelegramNotification(msg)

	return nil
}

func (p *FileProcessor) calculateHash(filePath string) (string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}

	return hex.EncodeToString(h.Sum(nil)), nil
}

func (p *FileProcessor) isTextFile(fileName string) bool {
	exts := []string{".txt", ".md", ".json", ".csv", ".go", ".py", ".js", ".ts", ".yml", ".yaml"}
	for _, ext := range exts {
		if strings.HasSuffix(strings.ToLower(fileName), ext) {
			return true
		}
	}
	return false
}

func (p *FileProcessor) getFilePreview(filePath string) string {
	f, err := os.Open(filePath)
	if err != nil {
		return ""
	}
	defer f.Close()

	buf := make([]byte, 1000) // First 1000 bytes
	n, err := f.Read(buf)
	if err != nil && err != io.EOF {
		return ""
	}
	return string(buf[:n])
}

func (p *FileProcessor) sendTelegramNotification(message string) {
	token := os.Getenv("TELEGRAM_BOT_TOKEN")
	chatID := os.Getenv("TELEGRAM_CHAT_ID")

	if token == "" || chatID == "" {
		return
	}

	url := fmt.Sprintf("https://api.telegram.org/bot%s/sendMessage", token)
	payload := map[string]string{
		"chat_id":    chatID,
		"text":       message,
		"parse_mode": "HTML",
	}
	jsonData, _ := json.Marshal(payload)

	resp, err := http.Post(url, "application/json", bytes.NewBuffer(jsonData))
	if err == nil {
		resp.Body.Close()
	}
}
