package repository

import (
	"context"
	"database/sql"
	"fmt"
	"math"

	"auto-reconcile/internal/entity"
	"auto-reconcile/internal/logger"

	"github.com/google/uuid"
)

type DiscrepancyRepo struct {
	db *sql.DB
}

func NewDiscrepancyRepo(db *sql.DB) *DiscrepancyRepo {
	return &DiscrepancyRepo{db: db}
}

func (r *DiscrepancyRepo) InsertMany(ctx context.Context, d []entity.Discrepancy) error {
	log := logger.Log.WithField("method", "InsertMany")

	if len(d) == 0 {
		log.Info("No discrepancies to insert")
		return nil
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		log.WithError(err).Error("Failed to begin transaction")
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
			log.Warn("Transaction rolled back")
		}
	}()

	stmt, err := tx.PrepareContext(ctx, `INSERT INTO discrepancies (id, registry_file_id, transaction_id, reason) VALUES ($1,$2,$3,$4)`)
	if err != nil {
		log.WithError(err).Error("Failed to prepare insert statement")
		return fmt.Errorf("prepare discrepancies insert: %w", err)
	}
	defer stmt.Close()

	for i := range d {
		if d[i].ID == uuid.Nil {
			d[i].ID = uuid.New()
		}
		_, err = stmt.ExecContext(ctx, d[i].ID, d[i].RegistryFileID, d[i].TransactionID, d[i].Reason)
		if err != nil {
			log.WithError(err).WithField("id", d[i].ID).Error("Failed to insert discrepancy")
			return fmt.Errorf("insert discrepancy: %w", err)
		}
	}

	if err = tx.Commit(); err != nil {
		log.WithError(err).Error("Failed to commit transaction")
		return fmt.Errorf("commit discrepancies: %w", err)
	}

	log.WithField("count", len(d)).Info("Inserted discrepancies successfully")
	return nil
}

func (r *DiscrepancyRepo) SumAmount(ctx context.Context, fileID uuid.UUID) (entity.Decimal, error) {
	log := logger.Log.WithField("method", "SumAmount")

	query := `SELECT COALESCE(SUM(t.amount), 0) FROM discrepancies d
              JOIN transactions t ON d.transaction_id = t.id
              WHERE d.registry_file_id = $1`

	var amount float64
	if err := r.db.QueryRowContext(ctx, query, fileID).Scan(&amount); err != nil {
		log.WithError(err).WithField("file_id", fileID).Error("Failed to sum discrepancies")
		return entity.Decimal{}, fmt.Errorf("sum discrepancies: %w", err)
	}

	cents := int64(math.Round(amount * 100))
	log.WithField("sum", cents).Info("Computed discrepancy sum")
	return entity.NewDecimal(cents), nil
}
