// Package subdefaults applies the defaults of the sub-configs a composition
// root holds but did not construct.
//
// It is for this module's own configs, whose defaults live in EnsureDefaults. A
// primitives-go config needs nothing from it: that module's configs are never
// written to, and each validates and builds from a defaulted copy of itself.
package subdefaults

import (
	"reflect"

	"github.com/primandproper/primitives-go/v3/errors"
)

// Ensure calls EnsureDefaults on every non-nil pointer sub-config of cfg that
// has one. cfg must be a non-nil pointer to a struct, and only its own fields
// are considered: defaulting further down is each sub-config's own business.
//
// Call it after cfgnorm.UnconfiguredToNil and never before. Defaulting first
// fills in every sub-config `env:",init"` allocated, and nothing would look
// unconfigured again.
func Ensure(cfg any) error {
	v := reflect.ValueOf(cfg)
	if v.Kind() != reflect.Pointer || v.IsNil() || v.Elem().Kind() != reflect.Struct {
		return errors.New("subdefaults: Ensure needs a non-nil pointer to a struct")
	}

	for _, field := range v.Elem().Fields() {
		if !field.CanInterface() || field.Kind() != reflect.Pointer || field.IsNil() {
			continue
		}

		if d, ok := field.Interface().(interface{ EnsureDefaults() }); ok {
			d.EnsureDefaults()
		}
	}

	return nil
}
