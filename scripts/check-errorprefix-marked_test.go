//go:build ignore

package main

import (
	"go/parser"
	"testing"
)

func TestResolverErrorPrefixes(t *testing.T) {
	const area = "internal/api/v1api/apigraph/area/"
	for _, example := range []struct {
		fileName, expression string
		isAllowed            bool
	}{
		{area + "read.go", `"area: missing"`, true},
		{area + "read.go", `"apigraph: missing"`, true},
		{area + "read.go", `"other: missing"`, false},
		{area + "read.go", `"apigraph: " + reason`, false},
		{area + "read.go", `prefix`, false},
		{area + "read_test.go", `"apigraph: missing"`, false},
		{area + "nested/read.go", `"apigraph: missing"`, false},
		{"internal/api/v1api/apigraph/testdata/read.go", `"apigraph: missing"`, false},
		{"internal/api/v1api/apigraphother/area/read.go", `"apigraph: missing"`, false},
		{"internal/api/v1api/area/read.go", `"apigraph: missing"`, false},
	} {
		argument, err := parser.ParseExpr(example.expression)
		if err != nil {
			t.Fatal(err)
		}
		if allowed := hasLiteralPrefix(example.fileName, "area: ", argument); allowed != example.isAllowed {
			t.Errorf("%s %s: allowed = %t, want %t", example.fileName, example.expression, allowed, example.isAllowed)
		}
	}
}
