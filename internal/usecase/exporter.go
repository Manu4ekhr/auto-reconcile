package usecase

import (
    "bytes"
    "fmt"
    "auto-reconcile/internal/entity"
)


func WriteRegInCSV(txs []entity.Transaction) ([]byte, error) {
    var buf bytes.Buffer
    buf.WriteString("DATE;AMOUNT;CURRENCY;ACCOUNT;PAYMENT_ID;HUMO_ID\n")
    for _, tx := range txs {
        paymentID := tx.PaymentID
        if paymentID == "" {
            paymentID = "\"\""
        }
        line := fmt.Sprintf("%s;%s;%s;%s;%s;%s\n",
            tx.Date.Format("2006-01-02 15:04:05"),
            tx.Amount.StringFixed(2),
            tx.Currency,
            tx.Account,
            paymentID,
            tx.HumoID,
        )
        buf.WriteString(line)
    }
    return buf.Bytes(), nil
}