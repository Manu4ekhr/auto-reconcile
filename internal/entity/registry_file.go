package entity

import (
    "time"
    "github.com/google/uuid"
)


type RegistryFile struct {
    ID        uuid.UUID `db:"id"`
    FileName  string    `db:"file_name"`  // UNIQUE
    FileType  string    `db:"file_type"`  // "reg-in"|"reg-out"
    Direction string    `db:"direction"`  // "agent"|"vendor"
    FileDate  time.Time `db:"file_date"`
    FileHash  string    `db:"file_hash"`  // sha256
    Status    string    `db:"status"`     // "sent"|"received"|"error"|"hash_mismatch"
    CreatedAt time.Time `db:"created_at"`
}