package types

import (
	"context"
	"github.com/google/uuid"
)

// EKOperation travels with a document and its subtasks, independently of
// trace sampling. Actor is for billing only, never an authorization identity.
type EKOperation struct {
	ID    string `json:"id"`
	Actor string `json:"actor"`
	Step  string `json:"-"`
}

const ekOperationKey ContextKey = "ek_billing_operation"

func NewEKOperation(ctx context.Context) *EKOperation {
	if !EKStandardEnabled() {
		return nil
	}
	if parent := EKOperationFromContext(ctx); parent != nil && parent.Step == "bulk" {
		return parent
	}
	actor, _ := UserIDFromContext(ctx)
	if actor == "" {
		actor = "system"
	}
	return &EKOperation{ID: uuid.NewString(), Actor: actor}
}
func EKOperationFromContext(ctx context.Context) *EKOperation {
	op, _ := ctx.Value(ekOperationKey).(*EKOperation)
	return op
}
func WithEKOperation(ctx context.Context, op *EKOperation, step string) context.Context {
	if op == nil {
		return ctx
	}
	local := *op
	local.Step = step
	return context.WithValue(ctx, ekOperationKey, &local)
}
