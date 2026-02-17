package s3writer

import (
	"fmt"
	"io"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/service/s3/s3manager"
	"github.com/aws/aws-sdk-go/service/s3/s3manager/s3manageriface"
	log "github.com/sirupsen/logrus"
	"rdsauditlogss3/internal/entity"
)

type s3Writer struct {
	uploader   s3manageriface.UploaderAPI
	bucketName string
	s3Prefix   string
	kmsKeyArn  string
}

func NewS3Writer(uploader s3manageriface.UploaderAPI, bucketName string, s3Prefix string, kmsKeyArn string) Writer {
	return &s3Writer{
		uploader:   uploader,
		bucketName: bucketName,
		s3Prefix:   s3Prefix,
		kmsKeyArn:  kmsKeyArn,
	}
}

func (s *s3Writer) WriteLogEntry(data entity.LogEntry) error {
	key := generateKey(s.s3Prefix, data.Timestamp, data.LogFileTimestamp)

	err := s.upload(key, data.LogLine)
	if err != nil {
		return fmt.Errorf("could not upload file to S3: %w", err)
	}
	return nil
}

func (s *s3Writer) upload(key string, data io.Reader) error {
	input := &s3manager.UploadInput{
		Bucket: aws.String(s.bucketName),
		Key:    aws.String(key),
		Body:   data,
	}

	if s.kmsKeyArn != "" {
		input.ServerSideEncryption = aws.String("aws:kms")
		input.SSEKMSKeyId = aws.String(s.kmsKeyArn)
	}

	_, err := s.uploader.Upload(input)
	if err != nil {
		return fmt.Errorf("failed to upload file: %w", err)
	}
	log.WithField("key", key).Info("File uploaded to S3")

	return nil
}

func generateKey(s3Prefix string, ts entity.LogEntryTimestamp, logFileTimestamp int64) string {
	datePart := fmt.Sprintf("year=%04d/month=%02d/day=%02d/hour=%02d", ts.Year, ts.Month, ts.Day, ts.Hour)
	filename := fmt.Sprintf("%d.log", logFileTimestamp)
	return fmt.Sprintf("%s/%s/%s", s3Prefix, datePart, filename)
}
