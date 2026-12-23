package validation_test

import (
	"reflect"
	"testing"

	. "github.com/xoctopus/x/testx"

	"github.com/xoctopus/httpx/internal/scanner"
	"github.com/xoctopus/httpx/internal/validation"
	_ "github.com/xoctopus/httpx/pkg/validation/validators"
)

// rules of a field are compiled once
func TestNewFromStructField(t *testing.T) {
	type T struct {
		A []int `json:"a" validate:"@slice<@int[1,3]>[1,2]"`
	}
	field := func() *scanner.Field {
		s, err := scanner.Structs.Scan(reflect.TypeFor[T]())
		Expect(t, err, Succeed())
		f, ok := s.Lookup("a")
		Expect(t, ok, BeTrue())
		return f
	}

	va1, err := validation.NewFromStructField(field())
	Expect(t, err, Succeed())
	va2, err := validation.NewFromStructField(field())
	Expect(t, err, Succeed())
	Expect(t, va1 == va2, BeTrue())
}
