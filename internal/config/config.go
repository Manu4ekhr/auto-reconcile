package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/sirupsen/logrus"
)

type Config struct {
	SFTP struct {
		Host           string
		Port           int
		User           string
		Password       string
		PrivateKeyPath string
		Dirs           struct {
			AgentIn   string
			VendorIn  string
			AgentOut  string
			VendorOut string
		}
	}
	Scheduler struct {
		SendTime  string
		PollEvery string
	}
	Telegram struct {
		Token  string
		ChatID int64
	}
	DB struct {
		DSN string
	}
	BRTPay struct {
		BaseURL   string
		PartnerID string
	}
	DBTPay struct {
		BaseURL   string
		PartnerID string
	}
	ABS struct {
		BaseURL string
	}
}

func Load(path string) (Config, error) {
	var cfg Config

	f, err := os.Open(path)
	if err != nil {
		logrus.WithError(err).WithField("path", path).Error("Cannot open config file")
		return cfg, fmt.Errorf("open config: %w", err)
	}
	defer f.Close()

	section := ""
	subsection := ""

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if !strings.Contains(line, ":") {
			continue
		}
		if !strings.HasPrefix(scanner.Text(), "  ") {
			section = strings.TrimSpace(strings.SplitN(line, ":", 2)[0])
			subsection = ""
			continue
		}
		if strings.HasPrefix(scanner.Text(), "  ") && !strings.HasPrefix(scanner.Text(), "    ") && strings.HasSuffix(line, ":") {
			subsection = strings.TrimSuffix(strings.TrimSpace(line), ":")
			continue
		}

		parts := strings.SplitN(strings.TrimSpace(line), ":", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		val := strings.TrimSpace(parts[1])
		val = strings.Trim(val, "'\"")

		if strings.HasPrefix(val, "${") && strings.HasSuffix(val, "}") {
			envKey := strings.TrimSuffix(strings.TrimPrefix(val, "${"), "}")
			if v, ok := os.LookupEnv(envKey); ok {
				val = v
			}
		}

		switch section {
		case "sftp":
			switch subsection {
			case "dirs":
				switch key {
				case "agent_in":
					cfg.SFTP.Dirs.AgentIn = val
				case "vendor_in":
					cfg.SFTP.Dirs.VendorIn = val
				case "agent_out":
					cfg.SFTP.Dirs.AgentOut = val
				case "vendor_out":
					cfg.SFTP.Dirs.VendorOut = val
				}
			default:
				switch key {
				case "host":
					cfg.SFTP.Host = val
				case "port":
					p, _ := strconv.Atoi(val)
					cfg.SFTP.Port = p
				case "user":
					cfg.SFTP.User = val
				case "password":
					cfg.SFTP.Password = val
				case "private_key_path":
					cfg.SFTP.PrivateKeyPath = val
				}
			}
		case "scheduler":
			switch key {
			case "send_time":
				cfg.Scheduler.SendTime = val
			case "poll_every":
				cfg.Scheduler.PollEvery = val
			}
		case "telegram":
			switch key {
			case "token":
				cfg.Telegram.Token = val
			case "chat_id":
				i, _ := strconv.ParseInt(val, 10, 64)
				cfg.Telegram.ChatID = i
			}
		case "db":
			if key == "dsn" {
				cfg.DB.DSN = val
			}
		case "brtpay":
			switch key {
			case "base_url":
				cfg.BRTPay.BaseURL = val
			case "partner_id":
				cfg.BRTPay.PartnerID = val
			}
		case "dbtpay":
			switch key {
			case "base_url":
				cfg.DBTPay.BaseURL = val
			case "partner_id":
				cfg.DBTPay.PartnerID = val
			}
		case "abs":
			if key == "base_url" {
				cfg.ABS.BaseURL = val
			}
		}
	}

	if err := scanner.Err(); err != nil {
		logrus.WithError(err).Error("Error scanning config file")
		return cfg, fmt.Errorf("read config: %w", err)
	}

	if cfg.SFTP.Host == "" || cfg.SFTP.Port == 0 || cfg.SFTP.User == "" {
		return cfg, errors.New("incomplete sftp configuration")
	}
	if cfg.SFTP.Password == "" && cfg.SFTP.PrivateKeyPath == "" {
		return cfg, errors.New("sftp auth required: set password or private_key_path")
	}
	if cfg.DB.DSN == "" {
		return cfg, errors.New("database DSN must be set")
	}
	if cfg.Scheduler.SendTime == "" || cfg.Scheduler.PollEvery == "" {
		return cfg, errors.New("scheduler configuration incomplete")
	}
	return cfg, nil
}

func (c Config) ParsePollEvery() (time.Duration, error) {
	return time.ParseDuration(c.Scheduler.PollEvery)
}

func (c Config) ParseSendTime() (int, int, error) {
	parts := strings.Split(c.Scheduler.SendTime, ":")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("invalid send_time format: %q", c.Scheduler.SendTime)
	}
	h, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, 0, err
	}
	m, err := strconv.Atoi(parts[1])
	if err != nil {
		return 0, 0, err
	}
	return h, m, nil
}
