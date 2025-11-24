package entity

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

type Decimal struct {
	cents int64
}

func NewDecimal(cents int64) Decimal {
	return Decimal{cents: cents}
}

func ParseDecimal(s string) (Decimal, error) {
	if s == "" {
		return Decimal{}, fmt.Errorf("empty decimal")
	}
	s = strings.ReplaceAll(s, ",", ".")
	parts := strings.SplitN(s, ".", 3)
	if len(parts) == 1 {
		i, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil {
			return Decimal{}, err
		}
		return Decimal{cents: i * 100}, nil
	}
	if len(parts) == 2 {
		whole, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil {
			return Decimal{}, err
		}
		fracStr := parts[1]
		if len(fracStr) > 2 {
			return Decimal{}, fmt.Errorf("too many decimal places: %q", s)
		}
		if len(fracStr) == 1 {
			fracStr += "0"
		}
		frac, err := strconv.ParseInt(fracStr, 10, 64)
		if err != nil {
			return Decimal{}, err
		}
		return Decimal{cents: whole*100 + frac}, nil
	}
	return Decimal{}, fmt.Errorf("invalid decimal format: %q", s)
}

func (d Decimal) Add(other Decimal) Decimal {
	return Decimal{cents: d.cents + other.cents}
}

func (d Decimal) Sub(other Decimal) Decimal {
	return Decimal{cents: d.cents - other.cents}
}

func (d Decimal) Int64() int64 {
	return d.cents
}

func (d Decimal) IsZero() bool {
	return d.cents == 0
}

func (d Decimal) StringFixed(places int32) string {
	if places <= 0 {
		return fmt.Sprintf("%d", d.cents/100)
	}
	scale := int64(math.Pow10(int(places)))
	whole := d.cents / 100
	frac := d.cents % 100
	return fmt.Sprintf("%d.%0*d", whole, places, frac*int64(scale)/100)
}

func (d Decimal) MarshalJSON() ([]byte, error) {
	return json.Marshal(d.StringFixed(2))
}

func (d *Decimal) UnmarshalJSON(data []byte) error {
	var f float64
	if err := json.Unmarshal(data, &f); err == nil {
		d.cents = int64(math.Round(f * 100))
		return nil
	}
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	dec, err := ParseDecimal(s)
	if err != nil {
		return err
	}
	*d = dec
	return nil
}
