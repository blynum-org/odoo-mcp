package main

import (
	"reflect"
	"testing"
)

func TestParseDomainEmpty(t *testing.T) {
	d, err := parseDomain("")
	if err != nil || len(d) != 0 {
		t.Fatalf("empty domain should be []: %v %v", d, err)
	}
}

func TestParseDomainSimple(t *testing.T) {
	d, err := parseDomain(`[["state","=","done"]]`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(d) != 1 {
		t.Fatalf("expected 1 condition, got %d", len(d))
	}
}

func TestParseDomainBadJSON(t *testing.T) {
	if _, err := parseDomain(`not-json`); err == nil {
		t.Fatalf("expected error on non-JSON domain")
	}
}

func TestParseStringListVariants(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"a,b,c", []string{"a", "b", "c"}},
		{" a , b ", []string{"a", "b"}},
		{`["x","y"]`, []string{"x", "y"}},
	}
	for _, tc := range cases {
		got := parseStringList(tc.in)
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("parseStringList(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestParseIntListVariants(t *testing.T) {
	cases := []struct {
		in   string
		want []int
		err  bool
	}{
		{"", nil, true},
		{"1,2,3", []int{1, 2, 3}, false},
		{" 7 , 8 ", []int{7, 8}, false},
		{`[10,20]`, []int{10, 20}, false},
		{"x,y", nil, true},
	}
	for _, tc := range cases {
		got, err := parseIntList(tc.in)
		if (err != nil) != tc.err {
			t.Errorf("parseIntList(%q) err=%v, want err=%v", tc.in, err, tc.err)
			continue
		}
		if !tc.err && !reflect.DeepEqual(got, tc.want) {
			t.Errorf("parseIntList(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestToAnyInts(t *testing.T) {
	got := toAnyInts([]int{1, 2, 3})
	want := []any{1, 2, 3}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("toAnyInts = %v, want %v", got, want)
	}
}
