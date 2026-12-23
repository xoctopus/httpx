package transformer_test

import (
	"bytes"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	. "github.com/xoctopus/x/testx"

	"github.com/xoctopus/httpx/internal/payload/path"
	"github.com/xoctopus/httpx/internal/payload/transformer"
	"github.com/xoctopus/httpx/internal/validation"
	"github.com/xoctopus/httpx/internal/validation/rule"
	"github.com/xoctopus/httpx/internal/validation/va"
	_ "github.com/xoctopus/httpx/pkg/validation/validators"
)

// TestParameterRule asserts that rules of request parameters take effect
func TestParameterRule(t *testing.T) {
	query := func(q string, v any) error {
		return transformer.UnmarshalUnderlyingRequest(httptest.NewRequest(http.MethodGet, "/?"+q, nil), v)
	}
	expectAt := func(t *testing.T, err error, pointer string) {
		x, ok := errors.AsType[*validation.PointerError](err)
		Expect(t, ok, BeTrue())
		Expect(t, string(x.Pointer()), Equal(pointer))
	}

	t.Run("Query", func(t *testing.T) {
		type params struct {
			N int      `in:"query" name:"n" validate:"@int[1,3]"`
			S string   `in:"query" name:"s,omitzero" validate:"@string[1,3]"`
			E string   `in:"query" name:"e,omitzero" validate:"@string{A,B}"`
			F *float64 `in:"query" name:"f,omitzero" validate:"@float64[0,1]"`
			B bool     `in:"query" name:"b,omitzero"`
		}
		v := &params{}
		Expect(t, query("n=2&s=abc&e=A&f=0.5&b=true", v), Succeed())
		Expect(t, *v.F, Equal(0.5))
		Expect(t, v.S, Equal("abc"))
		Expect(t, v.B, BeTrue())
		Expect(t, query("n=2", &params{}), Succeed())

		Expect(t, query("n=9", &params{}), IsCodeError(va.ERROR__OUT_OF_VALUE_RANGE))
		expectAt(t, query("n=9", &params{}), "/n")
		Expect(t, query("n=2&s=abcd", &params{}), IsCodeError(va.ERROR__OUT_OF_LENGTH))
		Expect(t, query("n=2&e=C", &params{}), IsCodeError(va.ERROR__OUT_OF_ENUMERATED_VALUES))
		Expect(t, query("n=2&f=1.5", &params{}), IsCodeError(va.ERROR__OUT_OF_VALUE_RANGE))
		Expect(t, query("n=2&b=x", &params{}), Failed())
	})
	t.Run("QueryMultiple", func(t *testing.T) {
		type params struct {
			IDs []int    `in:"query" name:"ids" validate:"@slice<@int[1,3]>[2,3]"`
			S   []string `in:"query" name:"s,omitzero" validate:"@slice<@string[1,3]>"`
		}
		v := &params{}
		Expect(t, query("ids=1&ids=2&ids=3&s=a&s=b", v), Succeed())
		Expect(t, v.IDs, Equal([]int{1, 2, 3}))
		Expect(t, v.S, Equal([]string{"a", "b"}))

		Expect(t, query("ids=1&ids=9", &params{}), IsCodeError(va.ERROR__OUT_OF_VALUE_RANGE))
		expectAt(t, query("ids=1&ids=9", &params{}), "/ids/1")
		Expect(t, query("ids=1&ids=2&s=abcd", &params{}), IsCodeError(va.ERROR__OUT_OF_LENGTH))
		expectAt(t, query("ids=1&ids=2&s=abcd", &params{}), "/s/0")
		Expect(t, query("ids=1", &params{}), IsCodeError(va.ERROR__OUT_OF_LENGTH))
		expectAt(t, query("ids=1", &params{}), "/ids")
		Expect(t, query("ids=1&ids=1&ids=1&ids=1", &params{}), IsCodeError(va.ERROR__OUT_OF_LENGTH))
	})
	t.Run("PathHeaderCookie", func(t *testing.T) {
		for loc, v := range map[string]any{
			"path": &struct {
				N int `in:"path" name:"n" validate:"@int[1,3]"`
			}{},
			"header": &struct {
				N int `in:"header" name:"n" validate:"@int[1,3]"`
			}{},
			"cookie": &struct {
				N int `in:"cookie" name:"n" validate:"@int[1,3]"`
			}{},
		} {
			t.Run(loc, func(t *testing.T) {
				req := httptest.NewRequest(http.MethodGet, "/", nil)
				req.SetPathValue("n", "9")
				req = req.WithContext(path.WithParamGetter(req.Context(), req))
				req.Header.Set("n", "9")
				req.AddCookie(&http.Cookie{Name: "n", Value: "9"})
				err := transformer.UnmarshalUnderlyingRequest(req, v)
				Expect(t, err, IsCodeError(va.ERROR__OUT_OF_VALUE_RANGE))
				x, _ := errors.AsType[*validation.PointerError](err)
				Expect(t, x.Location(), Equal(loc))
			})
		}
	})
	t.Run("Multipart", func(t *testing.T) {
		post := func(values url.Values) error {
			buf := bytes.NewBuffer(nil)
			w := multipart.NewWriter(buf)
			for k := range values {
				for _, v := range values[k] {
					_ = w.WriteField(k, v)
				}
			}
			_ = w.Close()
			req := httptest.NewRequest(http.MethodPost, "/", buf)
			req.Header.Set("Content-Type", w.FormDataContentType())
			return transformer.UnmarshalUnderlyingRequest(req, &struct {
				Data struct {
					N    int   `json:"n" validate:"@int[1,3]"`
					Tags []int `json:"tags,omitzero" validate:"@slice<@int[1,3]>[0,2]"`
				} `in:"body" mime:"multipart"`
			}{})
		}
		Expect(t, post(url.Values{"n": {"2"}, "tags": {"1", "2"}}), Succeed())
		Expect(t, post(url.Values{"n": {"9"}}), IsCodeError(va.ERROR__OUT_OF_VALUE_RANGE))
		expectAt(t, post(url.Values{"n": {"2"}, "tags": {"1", "9"}}), "/tags/1")
		Expect(t, post(url.Values{"n": {"2"}, "tags": {"1", "1", "1"}}), IsCodeError(va.ERROR__OUT_OF_LENGTH))
	})
	t.Run("InvalidRule", func(t *testing.T) {
		err := query("n=1", &struct {
			N int `in:"query" name:"n" validate:"@int[3,1]"`
		}{})
		Expect(t, err, IsCodeError(rule.ERROR__INVALID_VALUE_RANGE))
	})
	t.Run("BodyArrayLength", func(t *testing.T) {
		post := func(raw string) error {
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(raw))
			req.Header.Set("Content-Type", "application/json")
			return transformer.UnmarshalUnderlyingRequest(req, &struct {
				Body struct {
					Max []int `json:"max,omitzero" validate:"@slice<@int>[,3]"`
					Min []int `json:"min,omitzero" validate:"@slice<@int>[4,]"`
				} `in:"body" mime:"json"`
			}{})
		}
		Expect(t, post(`{"max":[1,1,1],"min":[1,1,1,1]}`), Succeed())
		Expect(t, post(`{"max":[1,1,1,1]}`), IsCodeError(va.ERROR__OUT_OF_LENGTH))
		Expect(t, post(`{"min":[1,1,1]}`), IsCodeError(va.ERROR__OUT_OF_LENGTH))
	})
}
