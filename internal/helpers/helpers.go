package helpers

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"time"

	"github.com/sirupsen/logrus"
)

// FormatYYYYMMDD formats date to BRTPay-compatible "YYYYMMDD"
func FormatYYYYMMDD(t time.Time) string {
	return t.Format("20060102")
}

// CanonicalString builds a canonical string for hashing
func CanonicalString(partnerID, startDate, endDate, timeZone string) string {
	str := fmt.Sprintf("partner_id=%s&start_date=%s&end_date=%s&time_zone=%s",
		partnerID, startDate, endDate, timeZone)

	if os.Getenv("DEBUG_HASH") == "1" {
		logrus.WithField("canonical", str).Debug("Canonical string created")
	}
	return str
}

// ComputeHMACSHA256 creates HMAC-SHA256 hash with the given secret
func ComputeHMACSHA256(canonical, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(canonical))
	sum := mac.Sum(nil)
	hash := hex.EncodeToString(sum)

	if os.Getenv("DEBUG_HASH") == "1" {
		logrus.WithField("hmac_sha256", hash).Debug("HMAC-SHA256 computed")
	}
	return hash
}

// ComputeSHA256 computes SHA256 hash with optional salt
func ComputeSHA256(canonical, salt string) string {
	h := sha256.New()
	h.Write([]byte(canonical))
	if salt != "" {
		h.Write([]byte(salt))
	}
	sum := h.Sum(nil)
	hash := hex.EncodeToString(sum)

	if os.Getenv("DEBUG_HASH") == "1" {
		logrus.WithFields(logrus.Fields{
			"input": canonical,
			"salt":  salt,
			"sha":   hash,
		}).Debug("SHA256 computed")
	}
	return hash
}
