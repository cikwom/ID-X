package evidence

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"regexp"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"
)

var s3BucketPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)
var s3PrefixPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

// S3RawStore stores already-encrypted evidence objects in a private S3-compatible
// bucket. Application-level AES-GCM encryption remains the responsibility of
// EncryptedStore, which must wrap this adapter before it is used by Processor.
type S3RawStore struct {
	client *s3.Client
	bucket string
	prefix string
}

func NewS3RawStore(ctx context.Context, endpoint, region, bucket, prefix, accessKey, secretKey string) (*S3RawStore, error) {
	endpoint = strings.TrimSpace(endpoint)
	region = strings.TrimSpace(region)
	bucket = strings.TrimSpace(bucket)
	prefix = strings.Trim(prefix, "/")
	if err := validateS3Endpoint(endpoint); err != nil {
		return nil, err
	}
	if region == "" || len(region) > 64 {
		return nil, errors.New("S3-compatible evidence region is required")
	}
	if !validS3Bucket(bucket) {
		return nil, errors.New("S3-compatible evidence bucket name is invalid")
	}
	if !s3PrefixPattern.MatchString(prefix) {
		return nil, errors.New("S3-compatible evidence prefix is invalid")
	}
	if strings.TrimSpace(accessKey) == "" || strings.TrimSpace(secretKey) == "" {
		return nil, errors.New("S3-compatible evidence credentials are required")
	}
	awsConfig := aws.Config{
		Region: region,
		Credentials: aws.NewCredentialsCache(credentials.NewStaticCredentialsProvider(
			strings.TrimSpace(accessKey), strings.TrimSpace(secretKey), "",
		)),
	}
	client := s3.NewFromConfig(awsConfig, func(options *s3.Options) {
		options.BaseEndpoint = aws.String(endpoint)
		options.UsePathStyle = true
	})
	store := &S3RawStore{client: client, bucket: bucket, prefix: prefix}
	if _, err := client.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: aws.String(bucket)}); err != nil {
		return nil, fmt.Errorf("verify private evidence bucket access: %w", err)
	}
	versioning, err := client.GetBucketVersioning(ctx, &s3.GetBucketVersioningInput{Bucket: aws.String(bucket)})
	if err != nil {
		return nil, fmt.Errorf("verify evidence bucket versioning: %w", err)
	}
	if string(versioning.Status) != "Enabled" {
		return nil, errors.New("evidence bucket versioning must be enabled before the bucket can be used")
	}
	return store, nil
}

func validateS3Endpoint(value string) error {
	parsed, err := url.Parse(value)
	if err != nil || !parsed.IsAbs() || parsed.Hostname() == "" || parsed.User != nil ||
		parsed.RawQuery != "" || parsed.Fragment != "" || (parsed.Path != "" && parsed.Path != "/") {
		return errors.New("S3-compatible evidence endpoint must be an absolute origin URL without credentials, path, query, or fragment")
	}
	if parsed.Scheme == "https" {
		return nil
	}
	if parsed.Scheme == "http" {
		host := strings.Trim(parsed.Hostname(), "[]")
		ip := net.ParseIP(host)
		if strings.EqualFold(host, "localhost") || (ip != nil && ip.IsLoopback()) {
			return nil
		}
	}
	return errors.New("S3-compatible evidence endpoint must use HTTPS (HTTP is allowed only on loopback for local development)")
}

func validS3Bucket(bucket string) bool {
	if !s3BucketPattern.MatchString(bucket) || strings.Contains(bucket, "..") ||
		strings.Contains(bucket, ".-") || strings.Contains(bucket, "-.") {
		return false
	}
	if net.ParseIP(bucket) != nil {
		return false
	}
	return true
}

func (s *S3RawStore) objectKey(key string) (string, error) {
	if s == nil || s.client == nil || !validObjectKey(key) {
		return "", ErrInvalidObjectKey
	}
	return s.prefix + "/" + key, nil
}

func (s *S3RawStore) PutRaw(ctx context.Context, key string, source io.Reader, limit int64) (int64, error) {
	fullKey, err := s.objectKey(key)
	if err != nil {
		return 0, err
	}
	if limit <= 0 || limit > MaxStoredEvidenceBytes {
		limit = MaxStoredEvidenceBytes
	}
	file, err := os.CreateTemp("", "id-x-s3-evidence-*")
	if err != nil {
		return 0, fmt.Errorf("create private S3 upload spool: %w", err)
	}
	path := file.Name()
	defer func() {
		_ = file.Close()
		_ = os.Remove(path)
	}()
	if err := file.Chmod(0600); err != nil {
		return 0, fmt.Errorf("secure private S3 upload spool: %w", err)
	}
	written, err := io.Copy(file, io.LimitReader(&contextReader{ctx: ctx, reader: source}, limit+1))
	if err != nil {
		return 0, fmt.Errorf("spool encrypted evidence for S3: %w", err)
	}
	if written == 0 {
		return 0, ErrEmptyEvidence
	}
	if written > limit {
		return 0, ErrEvidenceTooLarge
	}
	if err := file.Sync(); err != nil {
		return 0, fmt.Errorf("sync private S3 upload spool: %w", err)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return 0, fmt.Errorf("rewind private S3 upload spool: %w", err)
	}
	_, err = s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(s.bucket), Key: aws.String(fullKey),
		Body: file, ContentLength: aws.Int64(written),
		ContentType: aws.String("application/octet-stream"),
	})
	if err != nil {
		return 0, fmt.Errorf("write encrypted evidence to private S3 bucket: %w", err)
	}
	return written, nil
}

func (s *S3RawStore) OpenRaw(ctx context.Context, key string) (io.ReadCloser, error) {
	fullKey, err := s.objectKey(key)
	if err != nil {
		return nil, err
	}
	result, err := s.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucket), Key: aws.String(fullKey),
	})
	if err != nil {
		var apiError smithy.APIError
		if errors.As(err, &apiError) && (apiError.ErrorCode() == "NoSuchKey" || apiError.ErrorCode() == "NotFound") {
			return nil, fmt.Errorf("%w: evidence object not found", os.ErrNotExist)
		}
		return nil, fmt.Errorf("open encrypted evidence from private S3 bucket: %w", err)
	}
	if result.Body == nil {
		return nil, errors.New("private S3 evidence response has no body")
	}
	return result.Body, nil
}

func (s *S3RawStore) Delete(ctx context.Context, key string) error {
	fullKey, err := s.objectKey(key)
	if err != nil {
		return err
	}
	if _, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.bucket), Key: aws.String(fullKey),
	}); err != nil {
		return fmt.Errorf("delete encrypted evidence from private S3 bucket: %w", err)
	}
	return nil
}

type contextReader struct {
	ctx context.Context
	reader io.Reader
}

func (r *contextReader) Read(buffer []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(buffer)
}
