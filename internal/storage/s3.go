package storage

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"github.com/Muntader/snapkeep/internal/db"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/feature/s3/manager"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

type S3Config struct {
	Bucket       string
	Region       string
	Prefix       string
	Endpoint     string
	StorageClass string
	AccessKeyID  string
	SecretKey    string
}

func (sc *S3Config) ArchiveKey(project, year, month, day, archiveName string) string {
	return fmt.Sprintf("%s/%s/%s/%s/%s/%s", sc.Prefix, project, year, month, day, archiveName)
}

func (sc *S3Config) ManifestKey(project, year, month, day, timestamp string) string {
	return fmt.Sprintf("%s/%s/%s/%s/%s/%s.manifest.json", sc.Prefix, project, year, month, day, timestamp)
}

type clientHolder struct {
	mu     sync.RWMutex
	client *s3.Client
	cfg    *S3Config
}

var holder = &clientHolder{}

func InitClient(scfg *S3Config) error {
	c, err := newS3Client(scfg)
	if err != nil {
		return err
	}

	holder.mu.Lock()
	defer holder.mu.Unlock()
	holder.client = c
	holder.cfg = scfg
	return nil
}

func buildAWSConfig(scfg *S3Config) (aws.Config, error) {
	optFns := []func(*config.LoadOptions) error{
		config.WithRegion(scfg.Region),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(scfg.AccessKeyID, scfg.SecretKey, "")),
	}

	if scfg.Endpoint != "" {
		optFns = append(optFns, config.WithEndpointResolverWithOptions(
			aws.EndpointResolverWithOptionsFunc(func(service, region string, options ...interface{}) (aws.Endpoint, error) {
				return aws.Endpoint{URL: scfg.Endpoint, HostnameImmutable: true}, nil
			}),
		))
	}

	return config.LoadDefaultConfig(context.Background(), optFns...)
}

func newS3Client(scfg *S3Config) (*s3.Client, error) {
	awsCfg, err := buildAWSConfig(scfg)
	if err != nil {
		return nil, fmt.Errorf("aws config: %w", err)
	}
	return s3.NewFromConfig(awsCfg), nil
}

func withClient(fn func(client *s3.Client, cfg *S3Config) error) error {
	holder.mu.RLock()
	defer holder.mu.RUnlock()

	if holder.client == nil || holder.cfg == nil {
		return fmt.Errorf("S3 client not initialized")
	}
	return fn(holder.client, holder.cfg)
}

func withTimeout(timeout time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), timeout)
}

const uploadTimeout = 15 * time.Minute
const downloadRequestTimeout = 5 * time.Minute

func SaveConfig(scfg *S3Config) error {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := db.DB.Exec(
		`INSERT OR REPLACE INTO s3_config (id, bucket, region, prefix, endpoint, storage_class, created_at, updated_at)
		 VALUES (1, ?, ?, ?, ?, ?, COALESCE((SELECT created_at FROM s3_config WHERE id=1), ?), ?)`,
		scfg.Bucket, scfg.Region, scfg.Prefix, scfg.Endpoint, scfg.StorageClass, now, now,
	)
	return err
}

func LoadConfig() (*S3Config, error) {
	var sc S3Config
	var endpoint, storageClass *string
	err := db.DB.QueryRow(
		`SELECT bucket, region, COALESCE(prefix,'snapshots'), endpoint, storage_class FROM s3_config WHERE id=1`,
	).Scan(&sc.Bucket, &sc.Region, &sc.Prefix, &endpoint, &storageClass)
	if err != nil {
		return nil, fmt.Errorf("s3 config not found: %w", err)
	}
	if endpoint != nil {
		sc.Endpoint = *endpoint
	}
	if storageClass != nil {
		sc.StorageClass = *storageClass
	}
	return &sc, nil
}

func UploadFile(filePath, key string) error {
	f, err := os.Open(filePath)
	if err != nil {
		return fmt.Errorf("open file: %w", err)
	}
	defer f.Close()

	stat, err := f.Stat()
	if err != nil {
		return fmt.Errorf("stat file: %w", err)
	}

	return withClient(func(client *s3.Client, cfg *S3Config) error {
		uploader := manager.NewUploader(client)
		ctx, cancel := withTimeout(uploadTimeout)
		defer cancel()

		input := &s3.PutObjectInput{
			Bucket:        aws.String(cfg.Bucket),
			Key:           aws.String(key),
			Body:          f,
			ContentLength: aws.Int64(stat.Size()),
		}
		input.ServerSideEncryption = types.ServerSideEncryptionAes256
		if cfg.StorageClass != "" {
			input.StorageClass = types.StorageClass(cfg.StorageClass)
		}

		_, err := uploader.Upload(ctx, input)
		if err != nil {
			return fmt.Errorf("s3 upload: %w", err)
		}
		return nil
	})
}

func UploadBytes(data []byte, key, contentType string) error {
	return withClient(func(client *s3.Client, cfg *S3Config) error {
		ctx, cancel := withTimeout(uploadTimeout)
		defer cancel()

		input := &s3.PutObjectInput{
			Bucket:      aws.String(cfg.Bucket),
			Key:         aws.String(key),
			Body:        bytes.NewReader(data),
			ContentType: aws.String(contentType),
		}
		input.ServerSideEncryption = types.ServerSideEncryptionAes256
		if cfg.StorageClass != "" {
			input.StorageClass = types.StorageClass(cfg.StorageClass)
		}

		_, err := client.PutObject(ctx, input)
		if err != nil {
			return fmt.Errorf("upload bytes: %w", err)
		}
		return nil
	})
}

func DeleteObject(key string) error {
	return withClient(func(client *s3.Client, cfg *S3Config) error {
		ctx, cancel := withTimeout(uploadTimeout)
		defer cancel()

		_, err := client.DeleteObject(ctx, &s3.DeleteObjectInput{
			Bucket: aws.String(cfg.Bucket),
			Key:    aws.String(key),
		})
		return err
	})
}

func ReinitClient(scfg *S3Config) error {
	c, err := newS3Client(scfg)
	if err != nil {
		return fmt.Errorf("reinit s3 client: %w", err)
	}

	holder.mu.Lock()
	defer holder.mu.Unlock()
	holder.client = c
	holder.cfg = scfg
	return nil
}

type cancelOnClose struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (c *cancelOnClose) Close() error {
	err := c.ReadCloser.Close()
	c.cancel()
	return err
}

func DownloadObject(key string) (io.ReadCloser, int64, error) {
	var body io.ReadCloser
	var contentLength int64
	var cancel context.CancelFunc
	err := withClient(func(client *s3.Client, cfg *S3Config) error {
		ctx, c := context.WithTimeout(context.Background(), downloadRequestTimeout)
		cancel = c

		result, err := client.GetObject(ctx, &s3.GetObjectInput{
			Bucket: aws.String(cfg.Bucket),
			Key:    aws.String(key),
		})
		if err != nil {
			cancel()
			return fmt.Errorf("s3 download: %w", err)
		}
		body = &cancelOnClose{ReadCloser: result.Body, cancel: cancel}
		if result.ContentLength != nil {
			contentLength = *result.ContentLength
		}
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	return body, contentLength, nil
}

func TestConnection(scfg *S3Config) error {
	c, err := newS3Client(scfg)
	if err != nil {
		return fmt.Errorf("create s3 client: %w", err)
	}

	ctx, cancel := withTimeout(30 * time.Second)
	defer cancel()

	_, err = c.HeadBucket(ctx, &s3.HeadBucketInput{
		Bucket: aws.String(scfg.Bucket),
	})
	if err != nil {
		return fmt.Errorf("bucket %s not reachable: %w", scfg.Bucket, err)
	}
	log.Printf("Connection OK: bucket %s is accessible", scfg.Bucket)
	return nil
}
