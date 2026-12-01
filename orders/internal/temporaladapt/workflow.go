package temporaladapt

import (
	"github.com/google/uuid"
	"go.temporal.io/sdk/workflow"
)

func OrderWorkflow(ctx workflow.Context, orderID uuid.UUID) error {
	logger := workflow.GetLogger(ctx)
	logger.Info("order workflow started", "order_id", orderID.String())
	return nil
}
