package usecase

import (
	"context"
	"fmt"
	"time"

	"github.com/go-co-op/gocron"
	"github.com/sirupsen/logrus"
)

type Scheduler struct {
	r     *Reconciler
	cfg   ConfigAccessor
	loc   *time.Location
	sched *gocron.Scheduler
}

func NewScheduler(r *Reconciler, cfg ConfigAccessor, hour, minute int, pollEvery time.Duration, loc *time.Location) *Scheduler {
	return &Scheduler{
		r:     r,
		cfg:   cfg,
		loc:   loc,
		sched: gocron.NewScheduler(loc),
	}
}

func (s *Scheduler) Start(ctx context.Context) {
	// Ежедневная отправка реестра в указанное время
	_, err := s.sched.Every(1).Day().At("08:05").Do(func() {
		reportDate := time.Now().In(s.loc).AddDate(0, 0, -1).Truncate(24 * time.Hour)
		logrus.Infof("Плановая отправка реестра за дату: %s", reportDate.Format("2006-01-02"))
		if err := s.r.SendRegIn(ctx, reportDate); err != nil {
			logrus.WithError(err).Error("Ошибка при SendRegIn")
			_ = s.r.notif.Alert(ctx, fmt.Sprintf("SendRegIn error: %v", err))
			return
		}
		logrus.Info("Реестр успешно отправлен")
	})
	if err != nil {
		logrus.WithError(err).Fatal("Не удалось запланировать задачу отправки реестра")
	}

	// Периодический polling reg-out (например, каждые 5 минут)
	_, err = s.sched.Every(5).Minutes().Do(func() {
		logrus.Info("Запуск PollRegOut")
		if err := s.r.PollRegOut(ctx); err != nil {
			logrus.WithError(err).Error("Ошибка при PollRegOut")
			_ = s.r.notif.Alert(ctx, fmt.Sprintf("PollRegOut error: %v", err))
			return
		}
		logrus.Info("PollRegOut выполнен")
	})
	if err != nil {
		logrus.WithError(err).Fatal("Не удалось запланировать PollRegOut")
	}

	// Запуск задач
	s.sched.StartAsync()
}
