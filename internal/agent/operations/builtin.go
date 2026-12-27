package operations

import (
	"slices"
	"sync"

	docs "github.com/Tencent/WeKnora/docs"
	"github.com/Tencent/WeKnora/internal/types"
)

var (
	builtinOnce    sync.Once
	builtinCatalog *Catalog
	ekCatalog      *Catalog
	builtinErr     error
)

// Builtin returns the deployment's validated agent operations. Route checks
// and agent dispatch both use this catalog.
func Builtin() *Catalog {
	builtinOnce.Do(func() {
		var ops []Operation
		ops, builtinErr = FromSpec([]byte(docs.SwaggerInfo.ReadDoc()))
		if builtinErr == nil {
			builtinCatalog, builtinErr = NewCatalog(ops...)
		}
		if builtinErr == nil {
			// RegisterModelRoutes only exposes the built-in model list and
			// details in EK standard mode. Keep route drift checks intact.
			ops = slices.DeleteFunc(ops, func(op Operation) bool {
				return op.Domain() == "model" && op.ID != "model.list" && op.ID != "model.get"
			})
			ekCatalog, builtinErr = NewCatalog(ops...)
		}
	})
	if builtinErr != nil {
		panic(builtinErr)
	}
	if types.EKStandardEnabled() {
		return ekCatalog
	}
	return builtinCatalog
}
