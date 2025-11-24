package usecase

import (
	"context"
	"crypto/sha256"
	"fmt"
	"path"
	"strings"
	"time"

	"auto-reconcile/internal/adapter/sftp"
	"auto-reconcile/internal/entity"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
)

type SourceAdapter interface {
	FetchTransactions(ctx context.Context, date time.Time) ([]entity.Transaction, error)
}

type ABSClient interface {
	PostEntry(ctx context.Context, t entity.Transaction) error
}

type Notifier interface {
	Alert(ctx context.Context, text string) error
}

type registryRepo interface {
	Upsert(ctx context.Context, meta entity.RegistryFile) (entity.RegistryFile, error)
	GetByName(ctx context.Context, fileName string) (entity.RegistryFile, error)
}

type discrepancyRepo interface {
	InsertMany(ctx context.Context, d []entity.Discrepancy) error
	SumAmount(ctx context.Context, fileID uuid.UUID) (entity.Decimal, error)
}

type SFTPClient interface {
	Upload(ctx context.Context, data []byte, role string) error
	Download(ctx context.Context, remotePath string) ([]byte, error)
	List(ctx context.Context, remoteDir string) ([]string, error)
}

type Reconciler struct {
	brt   SourceAdapter
	dbt   SourceAdapter
	sftp  SFTPClient
	reg   registryRepo
	disc  discrepancyRepo
	abs   ABSClient
	notif Notifier
	cfg   ConfigAccessor
}

func NewReconciler(brt SourceAdapter, dbt SourceAdapter, sftpClient SFTPClient, regRepo registryRepo, discRepo discrepancyRepo, absClient ABSClient, notifier Notifier, cfg ConfigAccessor) *Reconciler {
	return &Reconciler{
		brt:   brt,
		dbt:   dbt,
		sftp:  sftpClient,
		reg:   regRepo,
		disc:  discRepo,
		abs:   absClient,
		notif: notifier,
		cfg:   cfg,
	}
}

func (r *Reconciler) SendRegIn(ctx context.Context, reportDate time.Time) error {
	now := time.Now()
	if now.Hour() < 8 || now.Hour() >= 17 {
		logrus.Warn("Попытка отправить реестр вне разрешённого времени (08:00 - 17:00)")
		return fmt.Errorf("отправка реестров доступна только с 08:00 до 17:00, текущее время: %02d:%02d", now.Hour(), now.Minute())
	}
	sources := []struct {
		name    string
		adapter SourceAdapter
	}{
		{name: "agent", adapter: r.brt},
		{name: "vendor", adapter: r.dbt},
	}
	for _, src := range sources {
		fileName := fmt.Sprintf("humo_partner_%s_reg-in.csv", reportDate.Format("2006-01-02"))
		logrus.Infof("Подготовка файла %s для отправки на SFTP (%s)", fileName, src.name)

		meta, err := r.reg.GetByName(ctx, fileName)
		if err == nil && meta.Status == "sent" {
			logrus.Infof("Файл %s уже отправлен ранее. Пропуск.", fileName)
			continue
		}

		txs, err := src.adapter.FetchTransactions(ctx, reportDate)
		if err != nil {
			logrus.WithError(err).Errorf("Не удалось получить транзакции от %s", src.name)
			return fmt.Errorf("fetch %s transactions: %w", src.name, err)
		}

		csvBytes, err := WriteRegInCSV(txs)
		if err != nil {
			logrus.WithError(err).Errorf("Не удалось экспортировать CSV для %s", src.name)
			return fmt.Errorf("export %s csv: %w", src.name, err)
		}

		hash := fmt.Sprintf("%x", sha256.Sum256(csvBytes))

		if err := r.sftp.Upload(ctx, csvBytes, src.name); err != nil {
			logrus.WithError(err).Errorf("Ошибка загрузки файла на SFTP для %s", src.name)
			return fmt.Errorf("upload %s reg-in: %w", src.name, err)
		}

		meta = entity.RegistryFile{
			FileName:  fileName,
			FileType:  "reg-in",
			Direction: src.name,
			FileDate:  reportDate,
			FileHash:  hash,
			Status:    "sent",
		}
		if _, err := r.reg.Upsert(ctx, meta); err != nil {
			logrus.WithError(err).Errorf("Не удалось сохранить метаинформацию по файлу %s", fileName)
			return fmt.Errorf("upsert %s reg-in meta: %w", src.name, err)
		}
		logrus.Infof("Успешно отправлен и зарегистрирован файл: %s", fileName)
	}
	return nil
}

func (r *Reconciler) PollRegOut(ctx context.Context) error {
	dirs := []struct {
		direction string
		dir       func() string
		adapter   SourceAdapter
	}{
		{direction: "agent", dir: r.cfg.GetAgentOutDir, adapter: r.brt},
		{direction: "vendor", dir: r.cfg.GetVendorOutDir, adapter: r.dbt},
	}
	for _, info := range dirs {
		remoteDir := info.dir()
		logrus.Infof("Проверка директории %s на наличие reg-out файлов...", remoteDir)

		names, err := r.sftp.List(ctx, remoteDir)
		if err != nil {
			logrus.WithError(err).Errorf("Ошибка чтения директории %s", remoteDir)
			return fmt.Errorf("list reg-out dir %s: %w", remoteDir, err)
		}
		for _, name := range names {
			if !strings.HasSuffix(name, "_reg-out.csv") {
				continue
			}
			meta, err := r.reg.GetByName(ctx, name)
			if err == nil && meta.Status == "received" {
				logrus.Debugf("Пропуск уже полученного файла: %s", name)
				continue
			}
			remotePath := path.Join(remoteDir, name)
			data, err := r.sftp.Download(ctx, remotePath)
			if err != nil {
				msg := fmt.Sprintf("Не удалось загрузить файл %s: %v", name, err)
				logrus.WithError(err).Error(msg)
				_ = r.notif.Alert(ctx, msg)
				continue
			}
			hash := sftp.Hash(data)
			if meta.FileHash != "" && meta.FileHash != hash {
				logrus.Warnf("⚠️ Хеш файла %s не совпадает", name)
				meta.FileHash = hash
				meta.Status = "hash_mismatch"
				if _, err := r.reg.Upsert(ctx, meta); err != nil {
					logrus.WithError(err).Errorf("Не удалось сохранить hash mismatch для %s", name)
					_ = r.notif.Alert(ctx, fmt.Sprintf("upsert hash mismatch for %s: %v", name, err))
				}
			}
			parts := strings.Split(name, "_")
			if len(parts) < 4 {
				logrus.Errorf("Неверный формат имени файла: %s", name)
				_ = r.notif.Alert(ctx, fmt.Sprintf("unexpected reg-out filename: %s", name))
				continue
			}
			dateStr := parts[2]
			date, err := time.Parse("2006-01-02", dateStr)
			if err != nil {
				logrus.WithError(err).Errorf("Невозможно распарсить дату %s", dateStr)
				_ = r.notif.Alert(ctx, fmt.Sprintf("cannot parse date in %s: %v", name, err))
				continue
			}
			remoteTxs, err := parseRegOutCSV(data, info.direction)
			if err != nil {
				logrus.WithError(err).Errorf("Ошибка чтения CSV данных из %s", name)
				_ = r.notif.Alert(ctx, fmt.Sprintf("cannot parse %s: %v", name, err))
				continue
			}
			localTxs, err := info.adapter.FetchTransactions(ctx, date)
			if err != nil {
				logrus.WithError(err).Errorf("Ошибка получения локальных транзакций по дате %s", date)
				_ = r.notif.Alert(ctx, fmt.Sprintf("fetch local transactions for %s: %v", name, err))
				continue
			}

			typedRemoteTxs, ok := remoteTxs.([]entity.Transaction)
			if !ok {
				return fmt.Errorf("unexpected type for remoteTxs")
			}

			discrepancies := computeDiscrepancies(info.direction, typedRemoteTxs, localTxs)
			meta = entity.RegistryFile{
				FileName:  name,
				FileType:  "reg-out",
				Direction: info.direction,
				FileDate:  date,
				FileHash:  hash,
				Status:    "received",
			}
			meta, err = r.reg.Upsert(ctx, meta)
			if err != nil {
				logrus.WithError(err).Errorf("Ошибка записи метаинформации для %s", name)
				_ = r.notif.Alert(ctx, fmt.Sprintf("upsert reg-out meta for %s: %v", name, err))
				continue
			}
			for i := range discrepancies {
				discrepancies[i].RegistryFileID = meta.ID
			}
			if len(discrepancies) > 0 {
				logrus.Warnf("Найдено %d расхождений в %s", len(discrepancies), name)
				if err := r.disc.InsertMany(ctx, discrepancies); err != nil {
					logrus.WithError(err).Errorf("Ошибка при записи расхождений для %s", name)
					_ = r.notif.Alert(ctx, fmt.Sprintf("insert discrepancies for %s: %v", name, err))
					continue
				}
				sum, err := r.disc.SumAmount(ctx, meta.ID)
				if err != nil {
					logrus.WithError(err).Errorf("Ошибка подсчёта суммы расхождений для %s", name)
					_ = r.notif.Alert(ctx, fmt.Sprintf("sum discrepancies for %s: %v", name, err))
					continue
				}
				_ = r.notif.Alert(ctx, fmt.Sprintf("Mismatch TJS %s", sum.StringFixed(2)))
			} else {
				if len(localTxs) > 0 {
					if err := r.abs.PostEntry(ctx, localTxs[0]); err != nil {
						logrus.WithError(err).Errorf("Ошибка отправки в ABS для %s", name)
						_ = r.notif.Alert(ctx, fmt.Sprintf("post ABS entry for %s: %v", name, err))
					} else {
						logrus.Infof("ABS entry отправлен для файла %s", name)
					}
				}
			}
			logrus.Infof("Обработка файла %s завершена", name)
		}
	}
	return nil
}

func computeDiscrepancies(direction string, remoteTxs []entity.Transaction, localTxs []entity.Transaction) []entity.Discrepancy {
	discrepancies := []entity.Discrepancy{}
	localMap := make(map[string]entity.Transaction)
	remoteMap := make(map[string]entity.Transaction)

	// Идентификатор: amount|currency|account|humo_id
	makeKey := func(t entity.Transaction) string {
		return fmt.Sprintf("%s|%s|%s|%s", t.Amount.StringFixed(2), t.Currency, t.Account, t.HumoID)
	}

	// Индексация
	for _, t := range localTxs {
		localMap[makeKey(t)] = t
	}
	for _, t := range remoteTxs {
		remoteMap[makeKey(t)] = t
	}

	// В локальных, но нет в партнёрских
	for k, t := range localMap {
		if _, ok := remoteMap[k]; !ok {
			discrepancies = append(discrepancies, entity.Discrepancy{
				ID:            uuid.New(),
				TransactionID: t.ID,
				Reason:        "MISSING_IN_PARTNER",
			})
		}
	}

	// В партнёрских, но нет в локальных
	for k, t := range remoteMap {
		if _, ok := localMap[k]; !ok {
			discrepancies = append(discrepancies, entity.Discrepancy{
				ID:            uuid.New(),
				TransactionID: t.ID,
				Reason:        "MISSING_IN_HUMO",
			})
		}
	}

	return discrepancies
}

func parseRegOutCSV(data []byte, s string) (any, error) {
	panic("unimplemented")
}
