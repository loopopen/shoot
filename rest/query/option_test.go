package query

import (
	"net/url"
	"testing"
	"time"
)

func TestSetQueryEncoding(t *testing.T) {
	when := time.Date(2024, 3, 8, 1, 2, 3, 0, time.FixedZone("CST", 8*3600))

	tests := []struct {
		name  string
		value any
		opt   *Option
		want  url.Values
	}{
		{name: "string", value: "go", want: url.Values{"q": {"go"}}},
		{name: "empty omitempty", value: "", opt: &Option{omitEmpty: true}, want: url.Values{}},
		{name: "zero int omitempty", value: 0, opt: &Option{omitEmpty: true}, want: url.Values{}},
		{name: "false omitempty", value: false, opt: &Option{omitEmpty: true}, want: url.Values{}},
		{name: "kept zero", value: 0, want: url.Values{"q": {"0"}}},
		{
			name:  "dateformat",
			value: when,
			opt:   &Option{dateFormat: "2006-01-02"},
			want:  url.Values{"q": {"2024-03-08"}},
		},
		{
			name:  "dateformat utc",
			value: when,
			opt:   &Option{dateFormat: "2006-01-02 15", utc: true},
			want:  url.Values{"q": {"2024-03-07 17"}},
		},
		{
			name:  "zero time",
			value: time.Time{},
			opt:   &Option{dateFormat: "2006-01-02"},
			want:  url.Values{"q": {"0001-01-01"}},
		},
		{
			name:  "zero time omitempty",
			value: time.Time{},
			opt:   &Option{dateFormat: "2006-01-02", omitEmpty: true},
			want:  url.Values{},
		},
		{
			name:  "unix",
			value: when,
			opt:   &Option{unix: true},
			want:  url.Values{"q": {"1709830923"}},
		},
		{
			name:  "unixmilli",
			value: when,
			opt:   &Option{unixMilli: true, utc: true},
			want:  url.Values{"q": {"1709830923000"}},
		},
		{
			name:  "repeat",
			value: []string{"a", "b"},
			want:  url.Values{"q": {"a", "b"}},
		},
		{
			name:  "csv",
			value: []string{"a", "b"},
			opt:   &Option{csv: true},
			want:  url.Values{"q": {"a,b"}},
		},
		{
			name:  "empty slice omitempty",
			value: []string{},
			opt:   &Option{omitEmpty: true},
			want:  url.Values{},
		},
		{
			name:  "time slice",
			value: []time.Time{when},
			opt:   &Option{dateFormat: "2006-01-02", csv: true},
			want:  url.Values{"q": {"2024-03-08"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q := url.Values{}
			if err := SetQuery(q, "q", tt.value, tt.opt); err != nil {
				t.Fatal(err)
			}
			if q.Encode() != tt.want.Encode() {
				t.Fatalf("query = %v, want %v", q, tt.want)
			}
		})
	}
}

func TestSetQuerySkipsNilPointers(t *testing.T) {
	q := url.Values{}
	var s *string
	if err := SetQuery(q, "q", s, nil); err != nil {
		t.Fatal(err)
	}
	text := "go"
	if err := SetQuery(q, "name", &text, nil); err != nil {
		t.Fatal(err)
	}
	when := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)
	if err := SetQuery(q, "day", &when, &Option{dateFormat: "2006-01-02"}); err != nil {
		t.Fatal(err)
	}
	items := []*string{nil, &text}
	if err := SetQuery(q, "item", items, nil); err != nil {
		t.Fatal(err)
	}
	got := q.Encode()
	want := url.Values{"name": {"go"}, "day": {"2024-01-02"}, "item": {"go"}}.Encode()
	if got != want {
		t.Fatalf("query = %s, want %s", got, want)
	}
}
