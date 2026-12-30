package file

import (
	"time"

	"rbac/server/internal/pkg/query"
	"rbac/server/internal/pkg/types"
)

type ListQuery struct {
	query.PageQuery
	Keyword string `form:"keyword"`
	BizType string `form:"bizType"`
}

type FileDTO struct {
	ID           types.ID  `json:"id"`
	StorageID    types.ID  `json:"storageId"`
	Driver       string    `json:"driver"`
	ObjectKey    string    `json:"objectKey"`
	OriginalName string    `json:"originalName"`
	Ext          string    `json:"ext"`
	MimeType     string    `json:"mimeType"`
	Size         int64     `json:"size"`
	SHA256       string    `json:"sha256"`
	BizType      string    `json:"bizType"`
	CreatedBy    types.ID  `json:"createdBy"`
	CreatedAt    time.Time `json:"createdAt"`
}

type DownloadURLDTO struct {
	URL       string `json:"url"`
	ExpiresIn int    `json:"expiresIn"`
}

type StorageConfigDTO struct {
	ID             types.ID  `json:"id"`
	Name           string    `json:"name"`
	Driver         string    `json:"driver"`
	IsDefault      bool      `json:"isDefault"`
	Inherited      bool      `json:"inherited"`
	BasePath       string    `json:"basePath"`
	Endpoint       string    `json:"endpoint"`
	Region         string    `json:"region"`
	Bucket         string    `json:"bucket"`
	KeyPrefix      string    `json:"keyPrefix"`
	AccessKeyID    string    `json:"accessKeyId"`
	HasSecret      bool      `json:"hasSecret"`
	ForcePathStyle bool      `json:"forcePathStyle"`
	Status         int16     `json:"status"`
	Remark         string    `json:"remark"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

type StorageConfigSaveRequest struct {
	Name            string `json:"name" binding:"required,max=64"`
	Driver          string `json:"driver" binding:"required,oneof=local s3"`
	IsDefault       bool   `json:"isDefault"`
	BasePath        string `json:"basePath" binding:"max=255"`
	Endpoint        string `json:"endpoint" binding:"max=255"`
	Region          string `json:"region" binding:"max=64"`
	Bucket          string `json:"bucket" binding:"max=128"`
	KeyPrefix       string `json:"keyPrefix" binding:"max=128"`
	AccessKeyID     string `json:"accessKeyId" binding:"max=128"`
	SecretAccessKey string `json:"secretAccessKey" binding:"max=256"`
	ForcePathStyle  bool   `json:"forcePathStyle"`
	Status          int16  `json:"status" binding:"required,oneof=1 2"`
	Remark          string `json:"remark" binding:"max=255"`
}
