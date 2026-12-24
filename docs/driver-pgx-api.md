# driver/pgx API Reference

Import path: `github.com/ecospec/go-deform/driver/pgx`

Package pgxdeform adapts native pgx connections, pools, and transactions to deform.

## Types

```go
type DB interface { Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error); Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error); BeginTx(ctx context.Context, txOptions pgx.TxOptions) (pgx.Tx, error) }
```

## Functions and Methods

```go
func Listen(ctx context.Context, conn *pgx.Conn, channel string) iter.Seq2[*pgconn.Notification, error]
func NewAdapter(db DB) TxBeginner
func NewClient(db DB, opts ...ClientOption) *Client
func TxFrom(ctx context.Context, db *Client) (pgx.Tx, bool)
func WrapTx(tx pgx.Tx) TxSession
```
