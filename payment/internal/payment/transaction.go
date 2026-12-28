package payment

import "errors"

type TxnStatus string

const (
	TxnStatusAuthorized TxnStatus = "authorized"
	TxnStatusCaptured   TxnStatus = "captured"
	TxnStatusVoided     TxnStatus = "voided"
	TxnStatusNotFound   TxnStatus = "not found"
)

var ErrTxnNotFound = errors.New("transaction not found")
