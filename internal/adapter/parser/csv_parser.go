package parser

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"strings"
	"time"

	"auto-reconcile/internal/entity"

	"github.com/google/uuid"
)

// ParseRegOutCSV парсит reg-out CSV файл и возвращает []entity.Transaction.
func ParseRegOutCSV(data []byte, direction string) ([]entity.Transaction, error) {
	reader := csv.NewReader(bytes.NewReader(data))
	reader.Comma = ';'
	reader.TrimLeadingSpace = true

	var txs []entity.Transaction
	line := 0

	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		line++
		if err != nil {
			return nil, fmt.Errorf("ошибка чтения CSV на строке %d: %w", line, err)
		}

		if len(record) < 7 {
			return nil, fmt.Errorf("неверное количество столбцов на строке %d", line)
		}

		// Пропуск заголовка
		if strings.EqualFold(record[0], "DATE") {
			continue
		}

		createdAt, err := time.Parse("2006-01-02T15:04:05", record[0])
		if err != nil {
			return nil, fmt.Errorf("ошибка парсинга DATE на строке %d: %w", line, err)
		}

		amount, err := entity.ParseDecimal(record[1])
		if err != nil {
			return nil, fmt.Errorf("ошибка парсинга AMOUNT на строке %d: %w", line, err)
		}

		account := record[3]
		paymentID := strings.TrimSpace(record[4])
		humoID := strings.TrimSpace(record[5])
		bank := strings.TrimSpace(record[6])

		tx := entity.Transaction{
			Account:   account,
			Amount:    amount,
			CreatedAt: createdAt,
			Bank:      bank,
			Direction: direction,
		}

		if paymentID != "" {
			if id, err := uuid.Parse(paymentID); err == nil {
				tx.ID = id
			}
		}

		if humoID != "" {
			tx.HumoID = humoID
		}

		txs = append(txs, tx)
	}

	return txs, nil
}
