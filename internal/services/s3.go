package services

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"path/filepath"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/credentials"
	"github.com/aws/aws-sdk-go/aws/session"
	"github.com/aws/aws-sdk-go/service/s3"
	"github.com/google/uuid"
)

// S3Service handles S3 operations
type S3Service struct {
	client *s3.S3
	bucket string
	region string
}

// NewS3Service creates a new S3 service instance
func NewS3Service(accessKey, secretKey, bucket, region string) (*S3Service, error) {
	if accessKey == "" || secretKey == "" {
		log.Println("⚠️ S3 credentials not configured. Asset upload will not work.")
		return &S3Service{bucket: bucket, region: region}, nil
	}

	sess, err := session.NewSession(&aws.Config{
		Region:      aws.String(region),
		Credentials: credentials.NewStaticCredentials(accessKey, secretKey, ""),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create AWS session: %w", err)
	}

	log.Println("✅ S3 service initialized")

	return &S3Service{
		client: s3.New(sess),
		bucket: bucket,
		region: region,
	}, nil
}

// UploadFile uploads a file to S3
func (s *S3Service) UploadFile(file *multipart.FileHeader, folder string) (string, string, error) {
	if s.client == nil {
		return "", "", fmt.Errorf("S3 not configured")
	}

	// Open the file
	src, err := file.Open()
	if err != nil {
		return "", "", fmt.Errorf("failed to open file: %w", err)
	}
	defer src.Close()

	// Read file content
	buffer := make([]byte, file.Size)
	if _, err := src.Read(buffer); err != nil {
		return "", "", fmt.Errorf("failed to read file: %w", err)
	}

	// Generate unique filename
	ext := filepath.Ext(file.Filename)
	filename := fmt.Sprintf("%s%s", uuid.New().String(), ext)
	key := fmt.Sprintf("%s/%s", folder, filename)

	// Upload to S3 with public-read ACL
	// Note: Your S3 bucket must have ACLs enabled for this to work.
	// See: Bucket Settings > Object Ownership > ACLs enabled
	_, err = s.client.PutObject(&s3.PutObjectInput{
		Bucket:      aws.String(s.bucket),
		Key:         aws.String(key),
		Body:        bytes.NewReader(buffer),
		ContentType: aws.String(file.Header.Get("Content-Type")),
		ACL:         aws.String("public-read"),
	})
	if err != nil {
		return "", "", fmt.Errorf("failed to upload to S3: %w", err)
	}

	// Generate public URL
	url := fmt.Sprintf("https://%s.s3.%s.amazonaws.com/%s", s.bucket, s.region, key)

	return key, url, nil
}

// UploadFromReader uploads bytes from a reader to S3
func (s *S3Service) UploadFromReader(reader *bytes.Reader, size int64, key, contentType string) (string, error) {
	if s.client == nil {
		return "", fmt.Errorf("S3 not configured")
	}

	// Upload to S3 with public-read ACL
	_, err := s.client.PutObject(&s3.PutObjectInput{
		Bucket:        aws.String(s.bucket),
		Key:           aws.String(key),
		Body:          reader,
		ContentLength: aws.Int64(size),
		ContentType:   aws.String(contentType),
		ACL:           aws.String("public-read"),
	})
	if err != nil {
		return "", fmt.Errorf("failed to upload to S3: %w", err)
	}

	// Generate public URL
	url := fmt.Sprintf("https://%s.s3.%s.amazonaws.com/%s", s.bucket, s.region, key)

	return url, nil
}

// UploadFileFromReader uploads a file from an io.Reader to S3
// This is useful when you have a file already opened from multipart form
func (s *S3Service) UploadFileFromReader(reader io.Reader, size int64, folder string, originalFilename string) (string, string, error) {
	if s.client == nil {
		return "", "", fmt.Errorf("S3 not configured")
	}

	// Read file content into buffer
	buffer := make([]byte, size)
	if _, err := io.ReadFull(reader, buffer); err != nil {
		return "", "", fmt.Errorf("failed to read file: %w", err)
	}

	// Generate unique filename
	ext := filepath.Ext(originalFilename)
	if ext == "" {
		ext = ".jpg" // Default to jpg
	}
	filename := fmt.Sprintf("%s%s", uuid.New().String(), ext)
	key := fmt.Sprintf("%s/%s", folder, filename)

	// Determine content type
	contentType := "application/octet-stream"
	switch strings.ToLower(ext) {
	case ".jpg", ".jpeg":
		contentType = "image/jpeg"
	case ".png":
		contentType = "image/png"
	case ".gif":
		contentType = "image/gif"
	case ".webp":
		contentType = "image/webp"
	}

	// Upload to S3 with public-read ACL
	_, err := s.client.PutObject(&s3.PutObjectInput{
		Bucket:        aws.String(s.bucket),
		Key:           aws.String(key),
		Body:          bytes.NewReader(buffer),
		ContentLength: aws.Int64(size),
		ContentType:   aws.String(contentType),
		ACL:           aws.String("public-read"),
	})
	if err != nil {
		return "", "", fmt.Errorf("failed to upload to S3: %w", err)
	}

	// Generate public URL
	url := fmt.Sprintf("https://%s.s3.%s.amazonaws.com/%s", s.bucket, s.region, key)

	return key, url, nil
}

// DeleteFile deletes a file from S3
func (s *S3Service) DeleteFile(key string) error {
	if s.client == nil {
		return fmt.Errorf("S3 not configured")
	}

	_, err := s.client.DeleteObject(&s3.DeleteObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return fmt.Errorf("failed to delete from S3: %w", err)
	}

	return nil
}

// GeneratePresignedURL generates a pre-signed URL for temporary access
func (s *S3Service) GeneratePresignedURL(key string, expiry time.Duration) (string, error) {
	if s.client == nil {
		return "", fmt.Errorf("S3 not configured")
	}

	req, _ := s.client.GetObjectRequest(&s3.GetObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})

	url, err := req.Presign(expiry)
	if err != nil {
		return "", fmt.Errorf("failed to generate presigned URL: %w", err)
	}

	return url, nil
}

