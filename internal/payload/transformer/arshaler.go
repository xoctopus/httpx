package transformer

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"fmt"
	"io"
	"iter"
	"net/http"
	"net/textproto"
	"net/url"
	"reflect"
	"sort"
	"strconv"
	"sync"

	"github.com/xoctopus/x/codex"

	"github.com/xoctopus/httpx/internal/payload"
	"github.com/xoctopus/httpx/internal/payload/content"
	"github.com/xoctopus/httpx/internal/payload/path"
	"github.com/xoctopus/httpx/internal/request"
	"github.com/xoctopus/httpx/internal/scanner"
	"github.com/xoctopus/httpx/internal/validation"
	"github.com/xoctopus/httpx/internal/validation/va"
)

// Arshaler marshals and unmarshals a request parameter struct, whose fields are
// located by `in` tag: header, path, query, cookie and body.
//
// A field is multiple when it is a slice or an array without `string` option,
// each element of it is one value of the parameter, eg: `?ids=1&ids=2`.
//
// Unmarshalling validates fields by their rules and fails fast on the first
// error, see UnmarshalRequest.
type Arshaler interface {
	// Type returns the type of the parameter struct
	Type() reflect.Type
	// Values yields the values of f for marshalling: the elements of a multiple
	// field, otherwise the field itself
	Values(f *scanner.Field) iter.Seq[reflect.Value]
	// ValuesForModification yields the indexes and pointers of n values of f to
	// unmarshal into. a multiple field is grown to hold n elements and yields
	// nothing when n is 0. a single field yields itself with index 0.
	ValuesForModification(f *scanner.Field, n int) iter.Seq2[int, reflect.Value]

	// MarshalValues marshals the values of f to texts, zero values are skipped
	// for fields with `omitempty` or `omitzero`
	MarshalValues(ctx context.Context, f *scanner.Field) (values []string, err error)
	// UnmarshalValues unmarshals texts into f. the default value of f is used
	// when values is empty, see UnmarshalFieldByReaders.
	UnmarshalValues(ctx context.Context, f *scanner.Field, values []string) error
	// UnmarshalFieldByReaders unmarshals and validates field f, one reader for
	// one value. each value is validated by the rule of f, or by the element
	// rule for a multiple field, whose whole is validated after all elements
	// (eg: length). a missing value of a required field is an error of
	// va.ERROR__MISSING_REQUIRED. the pointers of errors of a multiple field are
	// prefixed by the element index.
	UnmarshalFieldByReaders(ctx context.Context, f *scanner.Field, readers []io.ReadCloser) error

	// MarshalRequest builds a request of method to the path of segments, filled
	// with the fields
	MarshalRequest(ctx context.Context, method string, segments path.Segments) (*http.Request, error)
	// UnmarshalRequest unmarshals r into the fields location by location, the
	// body is unmarshalled once by the first body field. an error is located in
	// r: its location is one of payload.Locations and its pointer is relative
	// to the root of that location, eg: `/ids/1` in query, `/items/0` in body.
	UnmarshalRequest(r request.Request) error
	// UnmarshalUnderlyingRequest is UnmarshalRequest of a *http.Request
	UnmarshalUnderlyingRequest(r *http.Request) error
}

func NewRequest(ctx context.Context, method, path_ string, payload any) (*http.Request, error) {
	rv := reflect.ValueOf(payload)
	for rv.Kind() == reflect.Pointer {
		rv = rv.Elem()
	}
	return NewArshaler(rv).MarshalRequest(ctx, method, path.ParseSegments(path_))
}

func UnmarshalUnderlyingRequest(req *http.Request, x any) error {
	rv := reflect.ValueOf(x)
	if rv.Kind() != reflect.Pointer {
		return fmt.Errorf("unmarshal target MUST be a pointer value")
	}
	return NewArshaler(rv.Elem()).UnmarshalUnderlyingRequest(req)
}

func UnmarshalRequest(req request.Request, x any) error {
	rv := reflect.ValueOf(x)
	if rv.Kind() != reflect.Pointer {
		return fmt.Errorf("unmarshal target MUST be a pointer value")
	}
	return NewArshaler(rv.Elem()).UnmarshalRequest(req)
}

func NewArshaler(v reflect.Value) Arshaler {
	return &parameter{v}
}

type parameter struct {
	reflect.Value
}

func (p *parameter) Values(f *scanner.Field) iter.Seq[reflect.Value] {
	if !f.String {
		if f.Type.Kind() == reflect.Slice || f.Type.Kind() == reflect.Array {
			rv := f.GetOrNewAt(p.Value)
			return func(yield func(v reflect.Value) bool) {
				for i := 0; i < rv.Len(); i++ {
					if !yield(rv.Index(i)) {
						return
					}
				}
			}
		}
	}

	return func(yield func(v reflect.Value) bool) {
		if !yield(f.GetOrNewAt(p.Value)) {
			return
		}
	}
}

func (p *parameter) ValuesForModification(f *scanner.Field, n int) iter.Seq2[int, reflect.Value] {
	if f.Multiple() {
		if n == 0 {
			return func(yield func(int, reflect.Value) bool) {}
		}

		rv := f.GetOrNewAt(p.Value)
		if rv.Cap() < n {
			rv.Grow(n)
			rv.SetLen(n)
		}

		return func(yield func(i int, v reflect.Value) bool) {
			for i := 0; i < rv.Len(); i++ {
				if !yield(i, rv.Index(i).Addr()) {
					return
				}
			}
		}
	}

	return func(yield func(i int, v reflect.Value) bool) {
		if !yield(0, f.GetOrNewAt(p.Value).Addr()) {
			return
		}
	}
}

func (p *parameter) UnmarshalValues(ctx context.Context, f *scanner.Field, values []string) error {
	if len(values) == 0 {
		vv, err := validation.NewFromStructField(f)
		if err != nil {
			return err
		}

		if x, ok := vv.(validation.WithDefaults); ok {
			if v := x.Defaults(); len(v) > 0 {
				d := jsontext.Value(v)
				if d.Kind() == jsontext.KindString {
					unquoted, err := jsontext.AppendUnquote(nil, d)
					if err != nil {
						return err
					}
					d = unquoted
				}
				values = []string{string(d)}
			}
		}
	}

	readers := make([]io.ReadCloser, len(values))
	for i := range values {
		readers[i] = io.NopCloser(bytes.NewBufferString(values[i]))
	}
	return p.UnmarshalFieldByReaders(ctx, f, readers)
}

func (p *parameter) UnmarshalFieldByReaders(ctx context.Context, f *scanner.Field, readers []io.ReadCloser) error {
	for i, rv := range p.ValuesForModification(f, len(readers)) {
		t, err := New(rv.Elem().Type(), f.Tag.Get("mime"), ForUnmarshalling)
		if err != nil {
			return err
		}

		if i < len(readers) {
			err = t.Into(ctx, readers[i], scanner.WrapField(rv, f))
		} else {
			if !(f.Omitempty || f.Omitzero) {
				err = codex.New(va.ERROR__MISSING_REQUIRED)
			}
		}

		if err == nil {
			continue
		}

		if f.Multiple() {
			return validation.PrefixPointer(err, jsontext.Pointer("").AppendToken(strconv.Itoa(i)))
		}
		return err
	}

	// elements are validated one by one above, then validate the whole, eg: length
	if f.Multiple() && len(readers) > 0 {
		v, err := validation.NewFromStructField(f)
		if err != nil {
			return err
		}
		if x, ok := v.(validation.PostValidator); ok {
			return x.PostValidate(f.GetOrNewAt(p.Value))
		}
	}
	return nil
}

func (p *parameter) MarshalValues(ctx context.Context, f *scanner.Field) (values []string, err error) {
	for rv := range p.Values(f) {
		if rv.IsZero() {
			if f.Omitempty || f.Omitzero {
				continue
			}
		}

		var t Transformer

		t, err = New(rv.Type(), f.Tag.Get("mime"), ForMarshalling)
		if err != nil {
			return nil, err
		}

		b := bytes.NewBuffer(nil)

		if err = func() error {
			c, e := t.Prepare(ctx, rv)
			if e != nil {
				return e
			}
			defer func() { _ = c.Close() }()
			_, e = io.Copy(b, c)
			return e
		}(); err != nil {
			return nil, err
		}

		values = append(values, b.String())
	}

	return values, err
}

func (p *parameter) MarshalRequest(ctx context.Context, method string, segments path.Segments) (*http.Request, error) {
	s, err := scanner.Structs.Scan(p.Type())
	if err != nil {
		return nil, err
	}

	var (
		body    content.Content
		query   = url.Values{}
		header  = http.Header{}
		params  = path.Values{}
		cookies = url.Values{}
	)

	for f := range s.RangeIn("body") {
		rv := f.GetOrNewAt(p.Value)

		c, err := New(f.Type, f.Tag.Get("mime"), ForMarshalling)
		if err != nil {
			return nil, err
		}
		body, err = c.Prepare(ctx, rv)
		if err != nil {
			return nil, err
		}

		// skip following for only one body
		break
	}

	for f := range s.RangeIn("path") {
		values, err := p.MarshalValues(ctx, f)
		if err != nil {
			return nil, err
		}

		if len(values) > 0 {
			params[f.Name] = values[0]
		}
	}

	for f := range s.RangeIn("query") {
		values, err := p.MarshalValues(ctx, f)
		if err != nil {
			return nil, err
		}

		if values != nil {
			query[f.Name] = values
		}
	}

	for f := range s.RangeIn("header") {
		values, err := p.MarshalValues(ctx, f)
		if err != nil {
			return nil, err
		}

		if values != nil {
			header[textproto.CanonicalMIMEHeaderKey(f.Name)] = values
		}
	}

	req, err := http.NewRequestWithContext(ctx, method, segments.Encode(params), body)
	if err != nil {
		return nil, err
	}
	if body != nil {
		if t := body.ContentType(); t != "" {
			header.Set("Content-Type", t)
		}

		if n := body.ContentLength(); n > -1 {
			req.ContentLength = n
			header.Set("Content-Length", strconv.FormatInt(n, 10))
		}
	}
	req.Header = header
	if len(query) > 0 {
		req.URL.RawQuery = query.Encode()
	}

	for sf := range s.RangeIn("cookie") {
		values, err := p.MarshalValues(ctx, sf)
		if err != nil {
			return nil, err
		}

		if len(values) > 0 {
			cookies[sf.Name] = values
		}
	}

	if n := len(cookies); n > 0 {
		names := make([]string, n)
		i := 0
		for name := range cookies {
			names[i] = name
			i++
		}
		sort.Strings(names)

		for _, name := range names {
			values := cookies[name]

			for i := range values {
				req.AddCookie(&http.Cookie{
					Name:  name,
					Value: values[i],
				})
			}
		}
	}

	return req, err
}

func (p *parameter) UnmarshalUnderlyingRequest(r *http.Request) error {
	return p.UnmarshalRequest(request.From(r))
}

func (p *parameter) UnmarshalRequest(r request.Request) error {
	s, err := scanner.Structs.Scan(p.Type())
	if err != nil {
		return err
	}

	once := &sync.Once{}

	for loc := range payload.Locations {
		for f := range s.RangeIn(loc) {
			switch loc {
			case payload.BODY:
				once.Do(func() {
					body := r.Body()
					if body == nil {
						return
					}
					var (
						t  Transformer
						rv = f.GetOrNewAt(p.Value)
					)
					t, err = New(f.Type, f.Tag.Get("mime"), ForUnmarshalling)
					if err != nil {
						return
					}
					err = t.Into(r.Context(), body, rv.Addr())
				})
			default:
				// FIXME here should fix embedded fields
				err = p.UnmarshalValues(r.Context(), f, r.ValuesIn(loc, f.Name))
			}
			if err == nil {
				continue
			}

			// the position is a JSON Pointer relative to the root of loc:
			// the root of body is the whole body, the root of the others is
			// the parameters of loc, see status.Detail
			switch loc {
			case payload.BODY:
				// the root of body is the whole body. SKIPPED
			case payload.HEADER:
				err = validation.PrefixPointer(err, jsontext.Pointer("").AppendToken(textproto.CanonicalMIMEHeaderKey(f.Name)))
			default:
				err = validation.PrefixPointer(err, jsontext.Pointer("").AppendToken(f.Name))
			}
			return validation.WrapLocation(err, loc)
		}
	}

	return nil
}
