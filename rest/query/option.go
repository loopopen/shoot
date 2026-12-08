package query

import (
	"fmt"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"time"
)

//go:generate go run github.com/loopopen/shoot/cmd/shoot new -getset -opt -short -type=Option -ver=v0.0.0

// Option controls how one value is encoded into a query string.
// Zero options use the default encoding: scalars are printed, and slices
// repeat the key once per element.
type Option struct {
	dateFormat string
	unix       bool
	unixMilli  bool
	utc        bool
	csv        bool
	omitEmpty  bool
}

// SetQuery writes value into q under key.
// A nil opt uses the default encoding. Nil pointers are skipped.
// OmitEmpty also skips zero values.
// time.Time uses DateFormat, Unix, or UnixMilli when set; UTC converts the
// time before that formatting. Slices and arrays repeat the key, unless CSV
// joins them with commas.
func SetQuery(q url.Values, key string, value any, opt *Option) error {
	if q == nil {
		return fmt.Errorf("query values is nil")
	}
	if opt == nil {
		opt = &Option{}
	}
	v := reflect.ValueOf(value)
	if !v.IsValid() {
		return nil
	}
	for v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface {
		if v.IsNil() {
			return nil
		}
		v = v.Elem()
	}
	if opt.omitEmpty && queryZero(v) {
		return nil
	}
	if v.Kind() == reflect.Slice || v.Kind() == reflect.Array {
		return setQueryList(q, key, v, opt)
	}
	if opt.csv {
		return fmt.Errorf("csv requires a slice or array")
	}
	s, skip, err := formatQueryValue(v, opt)
	if err != nil || skip {
		return err
	}
	q.Set(key, s)
	return nil
}

func setQueryList(q url.Values, key string, v reflect.Value, opt *Option) error {
	elemOpt := *opt
	elemOpt.omitEmpty = false
	elemOpt.csv = false
	var parts []string
	for i := 0; i < v.Len(); i++ {
		s, skip, err := formatQueryValue(v.Index(i), &elemOpt)
		if err != nil {
			return err
		}
		if skip {
			continue
		}
		parts = append(parts, s)
	}
	if opt.csv {
		q.Set(key, strings.Join(parts, ","))
		return nil
	}
	for _, part := range parts {
		q.Add(key, part)
	}
	return nil
}

func formatQueryValue(v reflect.Value, opt *Option) (string, bool, error) {
	for v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface {
		if v.IsNil() {
			return "", true, nil
		}
		v = v.Elem()
	}
	if t, ok := v.Interface().(time.Time); ok {
		return formatQueryTime(t, opt), false, nil
	}
	if opt.dateFormat != "" || opt.unix || opt.unixMilli || opt.utc {
		return "", false, fmt.Errorf("dateformat, unix, unixmilli, and utc require time.Time")
	}
	return fmt.Sprint(v.Interface()), false, nil
}

func formatQueryTime(t time.Time, opt *Option) string {
	if opt.utc {
		t = t.UTC()
	}
	switch {
	case opt.dateFormat != "":
		return t.Format(opt.dateFormat)
	case opt.unix:
		return strconv.FormatInt(t.Unix(), 10)
	case opt.unixMilli:
		return strconv.FormatInt(t.UnixMilli(), 10)
	default:
		return fmt.Sprint(t)
	}
}

func queryZero(v reflect.Value) bool {
	if !v.IsValid() {
		return true
	}
	if t, ok := v.Interface().(time.Time); ok {
		return t.IsZero()
	}
	switch v.Kind() {
	case reflect.Slice, reflect.Map, reflect.Array:
		return v.Len() == 0
	default:
		return v.IsZero()
	}
}
