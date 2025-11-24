package entity

import "github.com/google/uuid"


type Discrepancy struct {
    ID             uuid.UUID `db:"id"`
    RegistryFileID uuid.UUID `db:"registry_file_id"`
    TransactionID  uuid.UUID `db:"transaction_id"`
    Reason         string    `db:"reason"` // "MISSING_IN_PARTNER"|"MISSING_IN_HUMO"
}