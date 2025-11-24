package repository

import (
	"auto-reconcile/internal/entity"
	"auto-reconcile/internal/logger"
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
)

type RegistryRepo struct {
	db *sql.DB
}

func NewRegistryRepo(db *sql.DB) *RegistryRepo {
	return &RegistryRepo{db: db}
}

func (r *RegistryRepo) Upsert(ctx context.Context, meta entity.RegistryFile) (entity.RegistryFile, error) {
	log := logger.Log.WithField("method", "Upsert")

	if meta.ID == uuid.Nil {
		meta.ID = uuid.New()
		meta.CreatedAt = time.Now()
	}

	query := `INSERT INTO registry_files (id, file_name, file_type, direction, file_date, file_hash, status, created_at)
              VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
              ON CONFLICT (file_name)
              DO UPDATE SET file_hash = EXCLUDED.file_hash, status = EXCLUDED.status
              RETURNING id, created_at`

	var id uuid.UUID
	var createdAt time.Time
	err := r.db.QueryRowContext(ctx, query, meta.ID, meta.FileName, meta.FileType, meta.Direction, meta.FileDate, meta.FileHash, meta.Status, meta.CreatedAt).Scan(&id, &createdAt)
	if err != nil {
		log.WithError(err).WithField("file", meta.FileName).Error("Failed to upsert registry file")
		return meta, fmt.Errorf("upsert registry file: %w", err)
	}

	meta.ID = id
	meta.CreatedAt = createdAt
	log.WithField("file", meta.FileName).Info("Registry file upserted")
	return meta, nil
}

func (r *RegistryRepo) GetByName(ctx context.Context, fileName string) (entity.RegistryFile, error) {
	log := logger.Log.WithField("method", "GetByName")

	var meta entity.RegistryFile
	query := `SELECT id, file_name, file_type, direction, file_date, file_hash, status, created_at
              FROM registry_files WHERE file_name=$1`

	row := r.db.QueryRowContext(ctx, query, fileName)
	err := row.Scan(&meta.ID, &meta.FileName, &meta.FileType, &meta.Direction, &meta.FileDate, &meta.FileHash, &meta.Status, &meta.CreatedAt)
	if err != nil {
		log.WithError(err).WithField("file", fileName).Error("Failed to get registry file by name")
		return meta, fmt.Errorf("get registry file by name: %w", err)
	}

	log.WithField("file", fileName).Info("Registry file loaded")
	return meta, nil
}
