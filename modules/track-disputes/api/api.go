// Package api holds the contract of the disputes service, and the Go code that
// is made from it.
//
// The contract is openapi.yaml. After you change it, run:
//
//	go generate ./api
package api

//go:generate go tool -modfile=../tools.mod oapi-codegen -config oapi-codegen.yaml openapi.yaml
