package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/feature/s3/manager"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"

	"csmoments.org/backend/internal/config"
)

type S3Storage struct {
	client        *s3.Client
	presignClient *s3.PresignClient
	uploader      *manager.Uploader
	bucket        string
	publicBaseURL string
}

// NewS3Storage builds a Storage backed by any S3-compatible endpoint
// (SeaweedFS in Phase 1, Yandex Object Storage in Phase 2), using the
// explicit static credentials and endpoint settings from cfg.
func NewS3Storage(ctx context.Context, cfg *config.Config) (*S3Storage, error) {
	if cfg.StorageEndpoint == "" {
		return nil, errors.New("STORAGE_ENDPOINT is required")
	}

	awsCfg, err := awsconfig.LoadDefaultConfig(ctx,
		awsconfig.WithRegion(cfg.StorageRegion),
		awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(
			cfg.StorageAccessKey, cfg.StorageSecretKey, "",
		)),
	)
	if err != nil {
		return nil, fmt.Errorf("loading aws config: %w", err)
	}

	client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(cfg.StorageEndpoint)
		o.UsePathStyle = cfg.StorageUsePathStyle
	})

	// Presigning uses a separate client so its signatures can be computed
	// against a different endpoint than the one this backend actually talks
	// to — see StoragePresignEndpoint's doc comment for why.
	presignEndpoint := cfg.StoragePresignEndpoint
	if presignEndpoint == "" {
		presignEndpoint = cfg.StorageEndpoint
	}
	presignTarget := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(presignEndpoint)
		o.UsePathStyle = cfg.StorageUsePathStyle
	})

	return &S3Storage{
		client:        client,
		presignClient: s3.NewPresignClient(presignTarget),
		uploader:      manager.NewUploader(client),
		bucket:        cfg.StorageBucket,
		publicBaseURL: cfg.StoragePublicBaseURL,
	}, nil
}

func (s *S3Storage) Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error {
	_, err := s.uploader.Upload(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(s.bucket),
		Key:           aws.String(key),
		Body:          r,
		ContentLength: aws.Int64(size),
		ContentType:   aws.String(contentType),
	})
	if err != nil {
		return fmt.Errorf("uploading %s: %w", key, err)
	}
	return nil
}

func (s *S3Storage) PresignGet(ctx context.Context, key string, expiry time.Duration, downloadFilename string) (string, error) {
	req, err := s.presignClient.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket:                     aws.String(s.bucket),
		Key:                        aws.String(key),
		ResponseContentDisposition: aws.String(fmt.Sprintf(`attachment; filename="%s"`, downloadFilename)),
	}, s3.WithPresignExpires(expiry))
	if err != nil {
		return "", fmt.Errorf("presigning %s: %w", key, err)
	}

	if s.publicBaseURL == "" {
		return req.URL, nil
	}
	return rewriteHost(req.URL, s.publicBaseURL)
}

func (s *S3Storage) PresignHead(ctx context.Context, key string, expiry time.Duration) (string, error) {
	req, err := s.presignClient.PresignHeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	}, s3.WithPresignExpires(expiry))
	if err != nil {
		return "", fmt.Errorf("presigning head %s: %w", key, err)
	}

	if s.publicBaseURL == "" {
		return req.URL, nil
	}
	return rewriteHost(req.URL, s.publicBaseURL)
}

func (s *S3Storage) Delete(ctx context.Context, key string) error {
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return fmt.Errorf("deleting %s: %w", key, err)
	}
	return nil
}

func (s *S3Storage) Head(ctx context.Context, key string) (*ObjectInfo, error) {
	out, err := s.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		var apiErr smithy.APIError
		if errors.As(err, &apiErr) && (apiErr.ErrorCode() == "NotFound" || apiErr.ErrorCode() == "NoSuchKey") {
			return nil, nil
		}
		return nil, fmt.Errorf("heading %s: %w", key, err)
	}

	info := &ObjectInfo{}
	if out.ContentLength != nil {
		info.Size = *out.ContentLength
	}
	if out.ContentType != nil {
		info.ContentType = *out.ContentType
	}
	if out.ETag != nil {
		info.ETag = *out.ETag
	}
	return info, nil
}

// rewriteHost swaps the scheme and host of presignedURL with those of
// publicBaseURL, leaving path, query (and therefore the SigV4 signature) untouched.
// This is the mechanism Phase 2 relies on to serve presigned URLs through
// Yandex CDN instead of the storage endpoint directly.
func rewriteHost(presignedURL, publicBaseURL string) (string, error) {
	presigned, err := url.Parse(presignedURL)
	if err != nil {
		return "", fmt.Errorf("parsing presigned URL: %w", err)
	}
	public, err := url.Parse(publicBaseURL)
	if err != nil {
		return "", fmt.Errorf("parsing public base URL: %w", err)
	}
	presigned.Scheme = public.Scheme
	presigned.Host = public.Host
	return presigned.String(), nil
}
