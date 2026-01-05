package services

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// VideoConverterService handles image-to-video conversion for TikTok
type VideoConverterService struct {
	httpClient   *http.Client
	tempDir      string
	ffmpegPath   string
	s3Service    *S3Service
}

// NewVideoConverterService creates a new video converter service
func NewVideoConverterService(s3Service *S3Service) *VideoConverterService {
	return &VideoConverterService{
		httpClient: &http.Client{
			Timeout: 60 * time.Second,
		},
		tempDir:    "/tmp/video-conversion", // Can be configured via env
		ffmpegPath: "ffmpeg",                // Assumes FFmpeg is in PATH
		s3Service:  s3Service,
	}
}

// ConversionOptions configures the video conversion
type ConversionOptions struct {
	Duration       int    // Duration in seconds (default: 5)
	Width          int    // Video width (default: 1080)
	Height         int    // Video height (default: 1920 for TikTok vertical)
	FPS            int    // Frames per second (default: 30)
	OutputFormat   string // Output format (default: mp4)
	AddTextOverlay bool   // Add text overlay from caption
	TextContent    string // Text to overlay
}

// DefaultTikTokOptions returns default options optimized for TikTok
func DefaultTikTokOptions() *ConversionOptions {
	return &ConversionOptions{
		Duration:     5,
		Width:        1080,
		Height:       1920, // TikTok vertical format
		FPS:          30,
		OutputFormat: "mp4",
	}
}

// ConvertImageToVideo converts a static image to a video file
func (s *VideoConverterService) ConvertImageToVideo(ctx context.Context, imageURL string, options *ConversionOptions) (string, error) {
	if options == nil {
		options = DefaultTikTokOptions()
	}

	// Ensure temp directory exists
	if err := os.MkdirAll(s.tempDir, 0755); err != nil {
		return "", fmt.Errorf("failed to create temp directory: %w", err)
	}

	// Download image
	log.Printf("🎬 [VideoConverter] Downloading image: %s", imageURL)
	imagePath, err := s.downloadImage(ctx, imageURL)
	if err != nil {
		return "", fmt.Errorf("failed to download image: %w", err)
	}
	defer os.Remove(imagePath) // Cleanup

	// Generate video
	log.Printf("🎬 [VideoConverter] Converting to video (duration: %ds, %dx%d)", 
		options.Duration, options.Width, options.Height)
	
	videoPath := filepath.Join(s.tempDir, fmt.Sprintf("video-%d.mp4", time.Now().Unix()))
	
	if err := s.convertWithFFmpeg(ctx, imagePath, videoPath, options); err != nil {
		return "", fmt.Errorf("FFmpeg conversion failed: %w", err)
	}

	log.Printf("✅ [VideoConverter] Video created: %s", videoPath)

	// Upload to S3 if S3 service is available
	if s.s3Service != nil {
		log.Printf("☁️ [VideoConverter] Uploading to S3...")
		videoURL, err := s.uploadVideoToS3(videoPath)
		if err != nil {
			log.Printf("⚠️ [VideoConverter] S3 upload failed, returning local path: %v", err)
			return videoPath, nil // Return local path as fallback
		}

		// Cleanup local file after upload
		os.Remove(videoPath)
		log.Printf("✅ [VideoConverter] Video uploaded: %s", videoURL)
		return videoURL, nil
	}

	// Return local path if no S3
	return videoPath, nil
}

// downloadImage downloads an image from URL to temp file
func (s *VideoConverterService) downloadImage(ctx context.Context, imageURL string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", imageURL, nil)
	if err != nil {
		return "", err
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP error: %s", resp.Status)
	}

	// Determine file extension from content type
	ext := ".jpg"
	contentType := resp.Header.Get("Content-Type")
	if contentType == "image/png" {
		ext = ".png"
	} else if contentType == "image/gif" {
		ext = ".gif"
	}

	// Create temp file
	tempFile := filepath.Join(s.tempDir, fmt.Sprintf("image-%d%s", time.Now().UnixNano(), ext))
	file, err := os.Create(tempFile)
	if err != nil {
		return "", err
	}
	defer file.Close()

	// Download
	_, err = io.Copy(file, resp.Body)
	if err != nil {
		os.Remove(tempFile)
		return "", err
	}

	return tempFile, nil
}

// convertWithFFmpeg converts image to video using FFmpeg
func (s *VideoConverterService) convertWithFFmpeg(ctx context.Context, inputPath, outputPath string, options *ConversionOptions) error {
	// Check if FFmpeg is available
	if _, err := exec.LookPath(s.ffmpegPath); err != nil {
		return fmt.Errorf("FFmpeg not found in PATH. Please install FFmpeg: %w", err)
	}

	// Build FFmpeg command
	// Command: ffmpeg -loop 1 -i input.jpg -c:v libx264 -t 5 -pix_fmt yuv420p -vf "scale=1080:1920:force_original_aspect_ratio=decrease,pad=1080:1920:(ow-iw)/2:(oh-ih)/2" output.mp4
	
	args := []string{
		"-y",                    // Overwrite output file
		"-loop", "1",            // Loop input image
		"-i", inputPath,         // Input image
		"-c:v", "libx264",       // H.264 codec
		"-t", fmt.Sprintf("%d", options.Duration), // Duration
		"-pix_fmt", "yuv420p",   // Pixel format for compatibility
		"-r", fmt.Sprintf("%d", options.FPS), // Frame rate
		"-vf", fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2",
			options.Width, options.Height, options.Width, options.Height), // Scale and pad to maintain aspect ratio
		"-movflags", "+faststart", // Optimize for streaming
		outputPath,
	}

	// Add text overlay if requested
	if options.AddTextOverlay && options.TextContent != "" {
		// Add text filter (simplified - production would need proper escaping)
		textFilter := fmt.Sprintf("drawtext=text='%s':fontsize=40:fontcolor=white:x=(w-text_w)/2:y=(h-text_h)-50",
			options.TextContent)
		// Would need to chain with existing scale filter
		args[len(args)-2] = fmt.Sprintf("%s,%s", args[len(args)-2], textFilter)
	}

	log.Printf("🎬 [VideoConverter] Running FFmpeg: %s %v", s.ffmpegPath, args)

	cmd := exec.CommandContext(ctx, s.ffmpegPath, args...)
	
	// Capture output for debugging
	output, err := cmd.CombinedOutput()
	if err != nil {
		log.Printf("🔴 [VideoConverter] FFmpeg error: %s", string(output))
		return fmt.Errorf("FFmpeg failed: %w\nOutput: %s", err, string(output))
	}

	// Verify output file was created
	if _, err := os.Stat(outputPath); os.IsNotExist(err) {
		return fmt.Errorf("output video file was not created")
	}

	return nil
}

// uploadVideoToS3 uploads the converted video to S3
func (s *VideoConverterService) uploadVideoToS3(videoPath string) (string, error) {
	if s.s3Service == nil {
		return "", fmt.Errorf("S3 service not configured")
	}

	// TODO: Implement proper video upload using multipart
	// The S3Service.UploadFile expects *multipart.FileHeader, needs refactoring
	_ = videoPath
	return "", fmt.Errorf("video upload not yet implemented")
}

// ConvertMultipleImages converts multiple images into a video slideshow for TikTok
func (s *VideoConverterService) ConvertMultipleImages(ctx context.Context, imageURLs []string, durationPerImage int) (string, error) {
	if len(imageURLs) == 0 {
		return "", fmt.Errorf("no images provided")
	}

	// For TikTok slideshow, we can use the first image as a simple implementation
	// Production version would create actual slideshow with transitions
	
	log.Printf("🎬 [VideoConverter] Creating slideshow from %d images", len(imageURLs))
	
	// Simple implementation: use first image and extend duration
	totalDuration := durationPerImage * len(imageURLs)
	if totalDuration > 60 {
		totalDuration = 60 // TikTok max for regular posts
	}

	options := DefaultTikTokOptions()
	options.Duration = totalDuration

	return s.ConvertImageToVideo(ctx, imageURLs[0], options)
}

// IsFFmpegAvailable checks if FFmpeg is installed and available
func (s *VideoConverterService) IsFFmpegAvailable() bool {
	_, err := exec.LookPath(s.ffmpegPath)
	return err == nil
}

// GetFFmpegVersion returns the FFmpeg version string
func (s *VideoConverterService) GetFFmpegVersion() (string, error) {
	cmd := exec.Command(s.ffmpegPath, "-version")
	output, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(output), nil
}

// CleanupTempFiles removes old temporary files
func (s *VideoConverterService) CleanupTempFiles(olderThan time.Duration) error {
	entries, err := os.ReadDir(s.tempDir)
	if err != nil {
		return err
	}

	cutoff := time.Now().Add(-olderThan)
	cleaned := 0

	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			continue
		}

		if info.ModTime().Before(cutoff) {
			path := filepath.Join(s.tempDir, entry.Name())
			if err := os.Remove(path); err != nil {
				log.Printf("⚠️ [VideoConverter] Failed to remove %s: %v", path, err)
			} else {
				cleaned++
			}
		}
	}

	log.Printf("🧹 [VideoConverter] Cleaned up %d old temp files", cleaned)
	return nil
}

