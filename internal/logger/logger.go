package logger

import (
	"os"
	"strings"

	"github.com/sirupsen/logrus"
)

var Log *logrus.Logger

func Init() {
	Log = logrus.New()

	// Выводим в stdout
	Log.SetOutput(os.Stdout)

	// Уровень логирования по умолчанию
	level := logrus.DebugLevel
	if envLevel := os.Getenv("LOG_LEVEL"); envLevel != "" {
		parsed, err := logrus.ParseLevel(strings.ToLower(envLevel))
		if err == nil {
			level = parsed
		}
	}
	Log.SetLevel(level)

	// Форматирование вывода
	Log.SetFormatter(&logrus.TextFormatter{
		FullTimestamp:   true,
		TimestampFormat: "2006-01-02 15:04:05",
		ForceColors:     true,
		PadLevelText:    true,
	})
}
