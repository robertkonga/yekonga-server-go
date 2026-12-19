package typeInfo

import (
	"github.com/robertkonga/yekonga-server-go/v3/plugins/graphql/language/ast"
)

// TypeInfoI defines the interface for TypeInfo Implementation
type TypeInfoI interface {
	Enter(node ast.Node)
	Leave(node ast.Node)
}
