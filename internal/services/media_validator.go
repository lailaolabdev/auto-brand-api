package services

import (
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"
)

// MediaValidatorService validates media files for social media posting
type MediaValidatorService struct {
	httpClient *http.Client
}

// NewMediaValidatorService creates a new media validator service
func NewMediaValidatorService() *MediaValidatorService {
	return &MediaValidatorService{
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// MediaValidationResult contains validation results
type MediaValidationResult struct {
	Valid        bool
	Error        error
	ErrorMessage string
	Warnings     []string
	FileSize     int64
	ContentType  string
	Width        int
	Height       int
}

// PlatformMediaRequirements defines media requirements per platform
type PlatformMediaRequirements struct {
	MaxImageSize      int64    // bytes
	MaxVideoSize      int64    // bytes
	SupportedImageFormats []string
	SupportedVideoFormats []string
	MaxImagesPerPost  int
	MinImageWidth     int
	MinImageHeight    int
	MaxVideoDuration  int // seconds
}

// GetPlatformRequirements returns media requirements for a platform
func GetPlatformRequirements(platform string) PlatformMediaRequirements {
	switch platform {
	case "facebook":
		return PlatformMediaRequirements{
			MaxImageSize:      8 * 1024 * 1024, // 8MB
			MaxVideoSize:      4 * 1024 * 1024 * 1024, // 4GB
			SupportedImageFormats: []string{"image/jpeg", "image/png", "image/gif", "image/bmp"},
			SupportedVideoFormats: []string{"video/mp4", "video/mov", "video/avi"},
			MaxImagesPerPost:  10, // Album limit
			MinImageWidth:     400,
			MinImageHeight:    225,
			MaxVideoDuration:  240 * 60, // 240 minutes
		}
	case "instagram":
		return PlatformMediaRequirements{
			MaxImageSize:      8 * 1024 * 1024, // 8MB
			MaxVideoSize:      100 * 1024 * 1024, // 100MB
			SupportedImageFormats: []string{"image/jpeg", "image/png"},
			SupportedVideoFormats: []string{"video/mp4", "video/mov"},
			MaxImagesPerPost:  10, // Carousel limit
			MinImageWidth:     320,
			MinImageHeight:    320,
			MaxVideoDuration:  60, // 60 seconds for feed, 15 for stories
		}
	case "tiktok":
		return PlatformMediaRequirements{
			MaxVideoSize:      287600000, // 287.6 MB
			SupportedVideoFormats: []string{"video/mp4", "video/mov", "video/webm"},
			MaxVideoDuration:  10 * 60, // 10 minutes
			MinImageWidth:     720,
			MinImageHeight:    720,
		}
	default:
		// Conservative defaults
		return PlatformMediaRequirements{
			MaxImageSize:      5 * 1024 * 1024,
			MaxVideoSize:      50 * 1024 * 1024,
			SupportedImageFormats: []string{"image/jpeg", "image/png"},
			SupportedVideoFormats: []string{"video/mp4"},
			MaxImagesPerPost:  10,
			MinImageWidth:     600,
			MinImageHeight:    600,
			MaxVideoDuration:  60,
		}
	}
}

// ValidateImageURL validates an image URL for a specific platform
func (s *MediaValidatorService) ValidateImageURL(imageURL string, platform string) *MediaValidationResult {
	result := &MediaValidationResult{
		Valid:    true,
		Warnings: []string{},
	}

	requirements := GetPlatformRequirements(platform)

	// Check URL format
	if !strings.HasPrefix(imageURL, "http://") && !strings.HasPrefix(imageURL, "https://") {
		result.Valid = false
		result.Error = fmt.Errorf("invalid URL format")
		result.ErrorMessage = "URL must start with http:// or https://"
		return result
	}

	// Make HEAD request to check file
	resp, err := s.httpClient.Head(imageURL)
	if err != nil {
		result.Valid = false
		result.Error = err
		result.ErrorMessage = fmt.Sprintf("Cannot access URL: %v", err)
		return result
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		result.Valid = false
		result.Error = fmt.Errorf("HTTP error: %s", resp.Status)
		result.ErrorMessage = fmt.Sprintf("URL returned status: %s", resp.Status)
		return result
	}

	// Check content type
	contentType := resp.Header.Get("Content-Type")
	result.ContentType = contentType

	if !s.isImageContentType(contentType) {
		result.Valid = false
		result.Error = fmt.Errorf("invalid content type: %s", contentType)
		result.ErrorMessage = fmt.Sprintf("Expected image, got: %s", contentType)
		return result
	}

	// Check if format is supported
	if !s.isSupportedFormat(contentType, requirements.SupportedImageFormats) {
		result.Valid = false
		result.Error = fmt.Errorf("unsupported format: %s", contentType)
		result.ErrorMessage = fmt.Sprintf("Platform %s doesn't support %s", platform, contentType)
		return result
	}

	// Check file size
	if resp.ContentLength > 0 {
		result.FileSize = resp.ContentLength

		if resp.ContentLength > requirements.MaxImageSize {
			result.Valid = false
			result.Error = fmt.Errorf("file too large")
			result.ErrorMessage = fmt.Sprintf("Image size %d bytes exceeds max %d bytes for %s",
				resp.ContentLength, requirements.MaxImageSize, platform)
			return result
		}

		// Warning if file is getting close to limit
		if float64(resp.ContentLength) > float64(requirements.MaxImageSize)*0.9 {
			result.Warnings = append(result.Warnings,
				fmt.Sprintf("Image size is close to platform limit (%d/%d bytes)",
					resp.ContentLength, requirements.MaxImageSize))
		}
	}

	log.Printf("✅ [MediaValidator] Image validated: %s (%s, %d bytes)", imageURL, contentType, result.FileSize)

	return result
}

// ValidateVideoURL validates a video URL for a specific platform
func (s *MediaValidatorService) ValidateVideoURL(videoURL string, platform string) *MediaValidationResult {
	result := &MediaValidationResult{
		Valid:    true,
		Warnings: []string{},
	}

	requirements := GetPlatformRequirements(platform)

	// Check URL format
	if !strings.HasPrefix(videoURL, "http://") && !strings.HasPrefix(videoURL, "https://") {
		result.Valid = false
		result.Error = fmt.Errorf("invalid URL format")
		result.ErrorMessage = "URL must start with http:// or https://"
		return result
	}

	// Make HEAD request to check file
	resp, err := s.httpClient.Head(videoURL)
	if err != nil {
		result.Valid = false
		result.Error = err
		result.ErrorMessage = fmt.Sprintf("Cannot access URL: %v", err)
		return result
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		result.Valid = false
		result.Error = fmt.Errorf("HTTP error: %s", resp.Status)
		result.ErrorMessage = fmt.Sprintf("URL returned status: %s", resp.Status)
		return result
	}

	// Check content type
	contentType := resp.Header.Get("Content-Type")
	result.ContentType = contentType

	if !s.isVideoContentType(contentType) {
		result.Valid = false
		result.Error = fmt.Errorf("invalid content type: %s", contentType)
		result.ErrorMessage = fmt.Sprintf("Expected video, got: %s", contentType)
		return result
	}

	// Check if format is supported
	if !s.isSupportedFormat(contentType, requirements.SupportedVideoFormats) {
		result.Valid = false
		result.Error = fmt.Errorf("unsupported format: %s", contentType)
		result.ErrorMessage = fmt.Sprintf("Platform %s doesn't support %s", platform, contentType)
		return result
	}

	// Check file size
	if resp.ContentLength > 0 {
		result.FileSize = resp.ContentLength

		if resp.ContentLength > requirements.MaxVideoSize {
			result.Valid = false
			result.Error = fmt.Errorf("file too large")
			result.ErrorMessage = fmt.Sprintf("Video size %d bytes exceeds max %d bytes for %s",
				resp.ContentLength, requirements.MaxVideoSize, platform)
			return result
		}

		// Warning if file is getting close to limit
		if float64(resp.ContentLength) > float64(requirements.MaxVideoSize)*0.9 {
			result.Warnings = append(result.Warnings,
				fmt.Sprintf("Video size is close to platform limit (%d/%d bytes)",
					resp.ContentLength, requirements.MaxVideoSize))
		}
	}

	log.Printf("✅ [MediaValidator] Video validated: %s (%s, %d bytes)", videoURL, contentType, result.FileSize)

	return result
}

// ValidateMultipleImages validates multiple image URLs for carousel/album
func (s *MediaValidatorService) ValidateMultipleImages(imageURLs []string, platform string) []*MediaValidationResult {
	requirements := GetPlatformRequirements(platform)
	results := make([]*MediaValidationResult, len(imageURLs))

	// Check count limit
	if len(imageURLs) > requirements.MaxImagesPerPost {
		for i := range results {
			if i < len(imageURLs) {
				results[i] = &MediaValidationResult{
					Valid:        false,
					Error:        fmt.Errorf("too many images"),
					ErrorMessage: fmt.Sprintf("Platform %s supports max %d images, got %d", platform, requirements.MaxImagesPerPost, len(imageURLs)),
				}
			}
		}
		return results
	}

	// Validate each image
	for i, imageURL := range imageURLs {
		results[i] = s.ValidateImageURL(imageURL, platform)
	}

	return results
}

// isImageContentType checks if content type is an image
func (s *MediaValidatorService) isImageContentType(contentType string) bool {
	contentType = strings.ToLower(strings.Split(contentType, ";")[0])
	return strings.HasPrefix(contentType, "image/")
}

// isVideoContentType checks if content type is a video
func (s *MediaValidatorService) isVideoContentType(contentType string) bool {
	contentType = strings.ToLower(strings.Split(contentType, ";")[0])
	return strings.HasPrefix(contentType, "video/")
}

// isSupportedFormat checks if content type is in supported formats list
func (s *MediaValidatorService) isSupportedFormat(contentType string, supportedFormats []string) bool {
	contentType = strings.ToLower(strings.Split(contentType, ";")[0])
	
	for _, supported := range supportedFormats {
		if strings.EqualFold(contentType, supported) {
			return true
		}
	}
	
	return false
}

// ValidatePostMedia validates all media in a post based on post type and platform
func (s *MediaValidatorService) ValidatePostMedia(imageURLs []string, videoURL *string, postType string, platform string) error {
	switch postType {
	case "video":
		if videoURL == nil || *videoURL == "" {
			return fmt.Errorf("video URL is required for video posts")
		}
		
		result := s.ValidateVideoURL(*videoURL, platform)
		if !result.Valid {
			return fmt.Errorf("video validation failed: %s", result.ErrorMessage)
		}

		// Log warnings
		for _, warning := range result.Warnings {
			log.Printf("⚠️ [MediaValidator] Warning: %s", warning)
		}

	case "carousel":
		if len(imageURLs) < 2 {
			return fmt.Errorf("carousel posts require at least 2 images")
		}

		results := s.ValidateMultipleImages(imageURLs, platform)
		for i, result := range results {
			if !result.Valid {
				return fmt.Errorf("image %d validation failed: %s", i+1, result.ErrorMessage)
			}

			// Log warnings
			for _, warning := range result.Warnings {
				log.Printf("⚠️ [MediaValidator] Image %d - Warning: %s", i+1, warning)
			}
		}

	case "single_image":
		if len(imageURLs) == 0 {
			return fmt.Errorf("at least one image URL is required")
		}

		result := s.ValidateImageURL(imageURLs[0], platform)
		if !result.Valid {
			return fmt.Errorf("image validation failed: %s", result.ErrorMessage)
		}

		// Log warnings
		for _, warning := range result.Warnings {
			log.Printf("⚠️ [MediaValidator] Warning: %s", warning)
		}

	default:
		return fmt.Errorf("unknown post type: %s", postType)
	}

	return nil
}

