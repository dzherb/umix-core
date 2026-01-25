package app

import (
	"fmt"
	"sync"
)

// Container is a map that contains initialized runtime dependencies.
//
// It's meant to simplify the app bootstrap process
// and should not be directly accessed outside a component's Start method.
type Container sync.Map

func NewContainer() *Container {
	return &Container{}
}

type DependencyKey string

func StoreDependency[T any](c *Container, key DependencyKey, value T) {
	(*sync.Map)(c).Store(key, value)
}

func GetDependency[T any](c *Container, key DependencyKey) (T, bool) {
	v, found := (*sync.Map)(c).Load(key)
	if found {
		res, ok := v.(T)
		if !ok {
			panic(
				fmt.Sprintf("di: unexpected type %T under the key %s", v, key),
			)
		}

		return res, found
	}

	var zero T

	return zero, false
}

// MustGetDependency retrieves a dependency from a container or panics.
// It's only meant to be used inside a component's Start method.
func MustGetDependency[T any](c *Container, key DependencyKey) T {
	v, ok := GetDependency[T](c, key)

	if !ok {
		panic(
			fmt.Sprintf(
				"di: key '%s' not found "+
					"(most likely the dependency is accessed before its initialization)",
				key,
			),
		)
	}

	return v
}
