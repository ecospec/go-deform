# deformtest API Reference

Import path: `github.com/ecospec/go-deform/deformtest`

Package deformtest helps to test code that uses deform.

## Functions and Methods

```go
func CheckModels(t testing.TB, rels ...Source)
func CheckRowFunc[T any](t testing.TB, fn func(*Row) T)
func Tx(t testing.TB, db *Client) context.Context
```
