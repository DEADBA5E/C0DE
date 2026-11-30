package shape

import "testing"

func TestGood(t *testing.T) {
	t.Run("slice", func(t *testing.T) {
		for _, tc := range []struct{ name string }{{"one"}} {
			t.Run(tc.name, func(t *testing.T) { t.Log("case") })
		}
	})
	t.Run("map", func(t *testing.T) {
		for name := range map[string]int{"one": 1} {
			t.Run(name, func(t *testing.T) {})
		}
	})
}

func TestFlat(t *testing.T) { // want "tests must contain group subtests"
	t.Log("flat")
}

func TestMissingCases(t *testing.T) {
	t.Run("group", func(t *testing.T) { // want "groups must contain table-driven case subtests"
		t.Log("flat group")
	})
}

func TestNoTable(t *testing.T) {
	t.Run("group", func(t *testing.T) {
		t.Run("case", func(t *testing.T) {}) // want "cases must run in a slice, array, or map table loop"
	})
}

func TestTooDeep(t *testing.T) {
	t.Run("group", func(t *testing.T) {
		for name := range map[string]int{"one": 1} {
			t.Run(name, func(t *testing.T) {
				t.Run("extra", func(t *testing.T) {}) // want "cases must be leaves"
			})
		}
	})
}

func TestConstantName(t *testing.T) {
	t.Run("group", func(t *testing.T) {
		for range []int{1} {
			t.Run("constant", func(t *testing.T) {}) // want "cases must run in a slice, array, or map table loop"
		}
	})
}

func helper(t *testing.T) {}
func TestCallback(t *testing.T) {
	t.Run("group", helper) // want "subtests must use inline"
}

func TestHelperClosure(t *testing.T) { // want "tests must contain group subtests"
	unused := func() { t.Run("hidden", helper) }
	_ = unused
}

func Testmain(t *testing.T)       {} // not a Go test entry point
func BenchmarkOther(b *testing.B) {}

func TestTableGroups(t *testing.T) {
	for _, group := range []string{"group"} {
		t.Run(group, func(t *testing.T) { // want "groups must be explicit subtests"
			for _, name := range []string{"case"} {
				t.Run(name, func(t *testing.T) {})
			}
		})
	}
}

func TestLoopGroups(t *testing.T) {
	for i := 0; i < 1; i++ {
		t.Run("group", func(t *testing.T) { // want "groups must be explicit subtests"
			for _, name := range []string{"case"} {
				t.Run(name, func(t *testing.T) {})
			}
		})
	}
}

func TestEmptyGroup(t *testing.T) {
	t.Run("", func(t *testing.T) { // want "groups must be explicit subtests"
		for _, name := range []string{"case"} {
			t.Run(name, func(t *testing.T) {})
		}
	})
}

func TestShortTest(t *testing.T) {
	if testing.Short() {
		t.Skip("slow")
	}
	t.Run("group", func(t *testing.T) {
		if testing.Short() {
			t.Skip("slow")
		}
		for _, name := range []string{"case"} {
			t.Run(name, func(t *testing.T) {})
		}
	})
}

func TestShortMisplaced(t *testing.T) {
	t.Run("group", func(t *testing.T) {
		t.Log("first")
		if testing.Short() { // want "testing.Short is only allowed"
			t.Skip("slow")
		}
		for _, name := range []string{"case"} {
			t.Run(name, func(t *testing.T) {
				if testing.Short() { // want "testing.Short is only allowed"
					t.Skip("slow")
				}
			})
		}
	})
}

func TestShortForms(t *testing.T) {
	if testing.Short() { // want "testing.Short is only allowed"
		t.SkipNow()
	}
	t.Run("group", func(t *testing.T) {
		if !testing.Short() { // want "testing.Short is only allowed"
			t.Skip("slow")
		}
		for _, name := range []string{"case"} {
			t.Run(name, func(t *testing.T) {})
		}
	})
}

func shortHelper() bool { return testing.Short() } // want "testing.Short is only allowed"

func TestConditionalGroup(t *testing.T) {
	if len(t.Name()) > 0 {
		t.Run("group", func(t *testing.T) { // want "groups must run unconditionally"
			for _, name := range []string{"case"} {
				t.Run(name, func(t *testing.T) {})
			}
		})
	}
}

func TestConditionalCase(t *testing.T) {
	t.Run("group", func(t *testing.T) {
		for _, name := range []string{"case"} {
			switch name {
			case "case":
				t.Run(name, func(t *testing.T) {}) // want "cases must run unconditionally"
			}
		}
	})
}

type direction int

func (d direction) String() string { return [...]string{"up", "down"}[d] }

func TestRuntimeName(t *testing.T) {
	t.Run("directions", func(t *testing.T) {
		for _, d := range []direction{0, 1} {
			t.Run(d.String(), func(t *testing.T) {}) // want "case name must resolve to a constant string"
		}
	})
}

func TestComputedTable(t *testing.T) {
	t.Run("group", func(t *testing.T) {
		for _, name := range names() {
			t.Run(name, func(t *testing.T) {}) // want "computed tables are unsupported"
		}
	})
}

func names() []string { return []string{"a"} }

func TestDuplicateCase(t *testing.T) {
	t.Run("group", func(t *testing.T) { // want "duplicate or runtime-colliding name"
		for _, name := range []string{"same", "same"} {
			t.Run(name, func(t *testing.T) {})
		}
	})
}
