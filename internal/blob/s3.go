package blob

import (
	"context"
	"fmt"
	"net/url"
	"os"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

type S3Config struct {
	Endpoint  string // Schema und Host, z. B. https://s3.lan:9000
	Bucket    string
	Region    string
	AccessKey string
	SecretKey string
}

type S3 struct {
	client *minio.Client
	bucket string
}

// NewS3 prüft beim Start, ob der Bucket erreichbar ist, damit Fehler nicht erst beim Hochladen auffallen.
func NewS3(ctx context.Context, c S3Config) (*S3, error) {
	u, err := url.Parse(c.Endpoint)
	if err != nil {
		return nil, fmt.Errorf("s3-adresse: %w", err)
	}
	client, err := minio.New(u.Host, &minio.Options{
		Creds: credentials.NewStaticV4(c.AccessKey, c.SecretKey, ""), Secure: u.Scheme == "https", Region: c.Region,
	})
	if err != nil {
		return nil, fmt.Errorf("s3 einrichten: %w", err)
	}
	ok, err := client.BucketExists(ctx, c.Bucket)
	if err != nil {
		return nil, fmt.Errorf("s3-bucket %q prüfen: %w", c.Bucket, err)
	}
	if !ok {
		return nil, fmt.Errorf("s3-bucket %q gibt es nicht", c.Bucket)
	}
	return &S3{client, c.Bucket}, nil
}

func key(sum string) string { return "blobs/" + sum[:2] + "/" + sum[2:4] + "/" + sum }

func missing(err error) bool { return minio.ToErrorResponse(err).Code == minio.NoSuchKey }

func (s *S3) Put(ctx context.Context, sum, path string) error {
	if err := check(sum); err != nil {
		return err
	}
	if _, err := s.client.StatObject(ctx, s.bucket, key(sum), minio.StatObjectOptions{}); err == nil {
		return os.Remove(path)
	} else if !missing(err) {
		return fmt.Errorf("s3 abfragen: %w", err)
	}
	if _, err := s.client.FPutObject(ctx, s.bucket, key(sum), path, minio.PutObjectOptions{ContentType: "application/octet-stream"}); err != nil {
		return fmt.Errorf("s3 schreiben: %w", err)
	}
	return os.Remove(path)
}

func (s *S3) Delete(ctx context.Context, sum string) error {
	if err := check(sum); err != nil {
		return err
	}
	// Fehlt das Objekt schon, meldet S3 trotzdem Erfolg.
	if err := s.client.RemoveObject(ctx, s.bucket, key(sum), minio.RemoveObjectOptions{}); err != nil {
		return fmt.Errorf("s3 löschen: %w", err)
	}
	return nil
}

func (s *S3) Open(ctx context.Context, sum string) (Object, error) {
	if err := check(sum); err != nil {
		return nil, err
	}
	o, err := s.client.GetObject(ctx, s.bucket, key(sum), minio.GetObjectOptions{})
	if err != nil {
		return nil, fmt.Errorf("s3 lesen: %w", err)
	}
	// GetObject fragt erst beim ersten Zugriff an.
	if _, err := o.Stat(); err != nil {
		o.Close()
		if missing(err) {
			return nil, ErrMissing
		}
		return nil, fmt.Errorf("s3 lesen: %w", err)
	}
	return o, nil
}
