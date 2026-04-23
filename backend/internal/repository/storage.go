package repository

import (
	"context"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"os"
	"strings"
)

type StorageRepository struct {
	s3Client   *minio.Client
	bucketName string
}

func NewStorageRepository(endpoint, accessKey, secretKey, bucket string) (*StorageRepository, error) {
	// Remove http:// or https:// prefix for minio client
	endpoint = strings.TrimPrefix(endpoint, "http://")
	endpoint = strings.TrimPrefix(endpoint, "https://")

	minioClient, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: false,
	})
	if err != nil {
		return nil, err
	}

	return &StorageRepository{
		s3Client:   minioClient,
		bucketName: bucket,
	}, nil
}

func (r *StorageRepository) WriteAt(ctx context.Context, path string, data []byte, offset int64) error {
	f, err := os.OpenFile(path, os.O_RDWR, 0644)
	if err != nil {
		return err
	}
	defer f.Close()

	_, err = f.WriteAt(data, offset)
	return err
}

func (r *StorageRepository) CreateEmptyFile(ctx context.Context, path string, size int64) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	return f.Truncate(size)
}

func (r *StorageRepository) PushToRemote(ctx context.Context, localPath, objectName string) error {
	// Ensure bucket exists
	exists, err := r.s3Client.BucketExists(ctx, r.bucketName)
	if err != nil {
		return err
	}
	if !exists {
		err = r.s3Client.MakeBucket(ctx, r.bucketName, minio.MakeBucketOptions{})
		if err != nil {
			return err
		}
	}

	_, err = r.s3Client.FPutObject(ctx, r.bucketName, objectName, localPath, minio.PutObjectOptions{})
	return err
}
