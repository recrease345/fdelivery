package payment



type TxnStatus string

const (
	TxnStatusAuthorized TxnStatus = "authorized"
	TxnStatusCaptured   TxnStatus = "captured"
	TxnStatusVoided     TxnStatus = "voided"
	TxnStatusNotFound   TxnStatus = "not found"
)


