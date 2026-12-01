package temporaladapt

import (
	"context"
	"errors"
	"fdelivery_orders/internal/order"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"
)

type Starter struct {
	client client.Client
}

func NewStarter(c client.Client) *Starter {
	return &Starter{client: c}
}

const TaskQueue = "orders-task-queue"

func (s *Starter) StartWorkflow(ctx context.Context, orderID uuid.UUID) error {
	opts := client.StartWorkflowOptions{
		ID:                    orderID.String(),
		WorkflowIDReusePolicy: enums.WORKFLOW_ID_REUSE_POLICY_REJECT_DUPLICATE,
		TaskQueue:             TaskQueue,
	}

	executeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	run, err := s.client.ExecuteWorkflow(executeCtx, opts, OrderWorkflow, orderID)
	if err != nil {
		var already *serviceerror.WorkflowExecutionAlreadyStarted
		if errors.As(err, &already) {
			return order.ErrWorkflowAlreadyStarted
		}

		return fmt.Errorf("execute workflow: %w", err)
	}

	_ = run

	return nil
}
