package subdefaults

import (
	"testing"

	"github.com/shoenig/test"
	"github.com/shoenig/test/must"
)

type defaulted struct{ Name string }

func (d *defaulted) EnsureDefaults() {
	if d.Name == "" {
		d.Name = "default"
	}
}

type plain struct{ Name string }

type root struct {
	Set     *defaulted
	Named   *defaulted
	Nil     *defaulted
	Plain   *plain
	private *defaulted
}

func TestEnsure(T *testing.T) {
	T.Parallel()

	T.Run("defaults the sub-configs that are present and have defaults", func(t *testing.T) {
		t.Parallel()

		cfg := &root{Set: &defaulted{}, Named: &defaulted{Name: "named"}, Plain: &plain{}, private: &defaulted{}}
		must.NoError(t, Ensure(cfg))

		test.EqOp(t, "default", cfg.Set.Name)
		test.EqOp(t, "named", cfg.Named.Name)
		test.Nil(t, cfg.Nil)
		test.EqOp(t, "", cfg.Plain.Name)
		test.EqOp(t, "", cfg.private.Name)
	})

	T.Run("refuses anything but a pointer to a struct", func(t *testing.T) {
		t.Parallel()

		test.Error(t, Ensure(nil))
		test.Error(t, Ensure(root{}))
		test.Error(t, Ensure((*root)(nil)))
	})
}
