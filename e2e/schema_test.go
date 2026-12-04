package e2e

import (
	"time"

	"github.com/ecospec/go-deform"
)

// Typed JSON payload structs shared across E2E tests.

type UserPrefs struct {
	Theme string `json:"theme,omitempty"`
	Null  string `json:"null,omitempty"`
}

type UserMetadata struct {
	Role   string     `json:"role,omitempty"`
	Tier   int        `json:"tier,omitempty"`
	Active bool       `json:"active,omitempty"`
	Score  float64    `json:"score,omitempty"`
	Tags   []string   `json:"tags,omitempty"`
	Prefs  *UserPrefs `json:"prefs,omitempty"`
}

type ProductSpecs struct {
	WarrantyMonths int    `json:"warranty_months,omitempty"`
	Origin         string `json:"origin,omitempty"`
}

type ProductAttrs struct {
	Brand    string       `json:"brand,omitempty"`
	Weight   float64      `json:"weight,omitempty"`
	Featured bool         `json:"featured,omitempty"`
	Colors   []string     `json:"colors,omitempty"`
	Specs    ProductSpecs `json:"specs,omitempty"`
}

type JobPayload struct {
	Task     string `json:"task,omitempty"`
	Priority int    `json:"priority,omitempty"`
	TargetID int64  `json:"target_id,omitempty"`
}

type AuditDetail struct {
	Actor  string         `json:"actor,omitempty"`
	Reason string         `json:"reason,omitempty"`
	Diff   map[string]any `json:"diff,omitempty"`
}

type WebhookPayload struct {
	EventType string `json:"event_type,omitempty"`
	Amount    int64  `json:"amount,omitempty"`
	Ref       string `json:"ref,omitempty"`
}

// Shared domain tables.

var Tenants = deform.NewTable(struct {
	deform.Meta `table:"tenants"`
	ID          deform.Col[int64]     `db:"id,pk,auto"`
	Slug        deform.Col[string]    `db:"slug"`
	Name        deform.Col[string]    `db:"name"`
	Plan        deform.Col[string]    `db:"plan,default"`
	Active      deform.Col[bool]      `db:"active,default"`
	CreatedAt   deform.Col[time.Time] `db:"created_at,default"`
}{})

var Categories = deform.NewTable(struct {
	deform.Meta `table:"categories"`
	ID          deform.Col[int64]     `db:"id,pk,auto"`
	TenantID    deform.Col[int64]     `db:"tenant_id"`
	ParentID    deform.NullCol[int64] `db:"parent_id"`
	Slug        deform.Col[string]    `db:"slug"`
	Name        deform.Col[string]    `db:"name"`
	Depth       deform.Col[int64]     `db:"depth,default"`
	SortOrder   deform.Col[int64]     `db:"sort_order,default"`
}{})

var Users = deform.NewTable(struct {
	deform.Meta `table:"users"`
	ID          deform.Col[int64]            `db:"id,pk,auto"`
	TenantID    deform.Col[int64]            `db:"tenant_id"`
	ManagerID   deform.NullCol[int64]        `db:"manager_id"`
	Email       deform.Col[string]           `db:"email"`
	Name        deform.Col[string]           `db:"name"`
	Bio         deform.NullCol[string]       `db:"bio"`
	Status      deform.Col[string]           `db:"status,default"`
	Balance     deform.Col[int64]            `db:"balance,default"`
	Score       deform.NullCol[float64]      `db:"score"`
	Version     deform.Col[int64]            `db:"version,default"`
	Metadata    deform.JSONCol[UserMetadata] `db:"metadata"`
	CreatedAt   deform.Col[time.Time]        `db:"created_at,default"`
	UpdatedAt   deform.NullCol[time.Time]    `db:"updated_at"`
	DeletedAt   deform.NullCol[time.Time]    `db:"deleted_at"`
}{})

var Products = deform.NewTable(struct {
	deform.Meta `table:"products"`
	ID          deform.Col[int64]            `db:"id,pk,auto"`
	TenantID    deform.Col[int64]            `db:"tenant_id"`
	CategoryID  deform.NullCol[int64]        `db:"category_id"`
	SKU         deform.Col[string]           `db:"sku"`
	Name        deform.Col[string]           `db:"name"`
	Price       deform.Col[int64]            `db:"price"`
	Stock       deform.Col[int64]            `db:"stock,default"`
	Weight      deform.Col[float64]          `db:"weight,default"`
	Active      deform.Col[bool]             `db:"active,default"`
	Attrs       deform.JSONCol[ProductAttrs] `db:"attrs"`
	Version     deform.Col[int64]            `db:"version,default"`
	CreatedAt   deform.Col[time.Time]        `db:"created_at,default"`
}{})

var Orders = deform.NewTable(struct {
	deform.Meta `table:"orders"`
	ID          deform.Col[int64]         `db:"id,pk,auto"`
	TenantID    deform.Col[int64]         `db:"tenant_id"`
	UserID      deform.Col[int64]         `db:"user_id"`
	OrderNo     deform.Col[string]        `db:"order_no"`
	Status      deform.Col[string]        `db:"status,default"`
	Total       deform.Col[int64]         `db:"total,default"`
	Note        deform.NullCol[string]    `db:"note"`
	PlacedAt    deform.Col[time.Time]     `db:"placed_at,default"`
	PaidAt      deform.NullCol[time.Time] `db:"paid_at"`
}{})

var OrderItems = deform.NewTable(struct {
	deform.Meta `table:"order_items"`
	ID          deform.Col[int64] `db:"id,pk,auto"`
	OrderID     deform.Col[int64] `db:"order_id"`
	ProductID   deform.Col[int64] `db:"product_id"`
	Quantity    deform.Col[int64] `db:"quantity"`
	UnitPrice   deform.Col[int64] `db:"unit_price"`
}{})

var LedgerEntries = deform.NewTable(struct {
	deform.Meta  `table:"ledger_entries"`
	ID           deform.Col[int64]      `db:"id,pk,auto"`
	TenantID     deform.Col[int64]      `db:"tenant_id"`
	UserID       deform.Col[int64]      `db:"user_id"`
	OrderID      deform.NullCol[int64]  `db:"order_id"`
	Kind         deform.Col[string]     `db:"kind"`
	Amount       deform.Col[int64]      `db:"amount"`
	BalanceAfter deform.Col[int64]      `db:"balance_after"`
	Reference    deform.NullCol[string] `db:"reference"`
	CreatedAt    deform.Col[time.Time]  `db:"created_at,default"`
}{})

var Jobs = deform.NewTable(struct {
	deform.Meta `table:"jobs"`
	ID          deform.Col[int64]          `db:"id,pk,auto"`
	Queue       deform.Col[string]         `db:"queue,default"`
	Status      deform.Col[string]         `db:"status,default"`
	Priority    deform.Col[int64]          `db:"priority,default"`
	Attempts    deform.Col[int64]          `db:"attempts,default"`
	DedupeKey   deform.NullCol[string]     `db:"dedupe_key"`
	Payload     deform.JSONCol[JobPayload] `db:"payload"`
	LockedBy    deform.NullCol[string]     `db:"locked_by"`
	RunAt       deform.Col[time.Time]      `db:"run_at,default"`
	LockedAt    deform.NullCol[time.Time]  `db:"locked_at"`
	CreatedAt   deform.Col[time.Time]      `db:"created_at,default"`
}{})

var AuditLogs = deform.NewTable(struct {
	deform.Meta `table:"audit_logs"`
	ID          deform.Col[int64]           `db:"id,pk,auto"`
	TenantID    deform.Col[int64]           `db:"tenant_id"`
	UserID      deform.NullCol[int64]       `db:"user_id"`
	Action      deform.Col[string]          `db:"action"`
	EntityType  deform.Col[string]          `db:"entity_type"`
	EntityID    deform.Col[int64]           `db:"entity_id"`
	Detail      deform.JSONCol[AuditDetail] `db:"detail"`
	CreatedAt   deform.Col[time.Time]       `db:"created_at,default"`
}{})

var WebhookEvents = deform.NewTable(struct {
	deform.Meta    `table:"webhook_events"`
	ID             deform.Col[int64]              `db:"id,pk,auto"`
	TenantID       deform.Col[int64]              `db:"tenant_id"`
	IdempotencyKey deform.Col[string]             `db:"idempotency_key"`
	Provider       deform.Col[string]             `db:"provider"`
	Status         deform.Col[string]             `db:"status,default"`
	Payload        deform.JSONCol[WebhookPayload] `db:"payload"`
	Attempts       deform.Col[int64]              `db:"attempts,default"`
	ReceivedAt     deform.Col[time.Time]          `db:"received_at,default"`
	ProcessedAt    deform.NullCol[time.Time]      `db:"processed_at"`
}{})

// Sessions targets the secondary "auth" schema on PostgreSQL ("auth"."sessions").
// On MySQL and SQLite (default SchemaIgnore), deform resolves it to "sessions".
var Sessions = deform.NewTable(struct {
	deform.Meta `table:"sessions" schema:"auth"`
	ID          deform.Col[int64]         `db:"id,pk,auto"`
	UserID      deform.Col[int64]         `db:"user_id"`
	Token       deform.Col[string]        `db:"token"`
	IPAddress   deform.NullCol[string]    `db:"ip_address"`
	UserAgent   deform.NullCol[string]    `db:"user_agent"`
	ExpiresAt   deform.Col[time.Time]     `db:"expires_at"`
	RevokedAt   deform.NullCol[time.Time] `db:"revoked_at"`
	CreatedAt   deform.Col[time.Time]     `db:"created_at,default"`
}{})

// sharedTablesResetOrder lists tables in child-before-parent FK order.
var sharedTablesResetOrder = []string{
	"sessions",
	"webhook_events",
	"audit_logs",
	"jobs",
	"ledger_entries",
	"order_items",
	"orders",
	"products",
	"users",
	"categories",
	"tenants",
}

func schemaDDL(kind TargetKind) []string {
	switch kind {
	case TargetPostgresStdlib, TargetPostgresPGX:
		return postgresDDL
	case TargetMySQL:
		return mysqlDDL
	case TargetSQLite:
		return sqliteDDL
	default:
		panic("unknown target kind: " + string(kind))
	}
}

var postgresDDL = []string{
	`CREATE SCHEMA IF NOT EXISTS auth`,

	`CREATE TABLE IF NOT EXISTS tenants (
		id BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
		slug TEXT NOT NULL,
		name TEXT NOT NULL,
		plan TEXT NOT NULL DEFAULT 'free',
		active BOOLEAN NOT NULL DEFAULT TRUE,
		created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
		CONSTRAINT uq_tenants_slug UNIQUE (slug)
	)`,

	`CREATE TABLE IF NOT EXISTS categories (
		id BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
		tenant_id BIGINT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
		parent_id BIGINT NULL REFERENCES categories(id) ON DELETE SET NULL,
		slug TEXT NOT NULL,
		name TEXT NOT NULL,
		depth BIGINT NOT NULL DEFAULT 0,
		sort_order BIGINT NOT NULL DEFAULT 0,
		CONSTRAINT uq_categories_tenant_slug UNIQUE (tenant_id, slug)
	)`,

	`CREATE TABLE IF NOT EXISTS users (
		id BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
		tenant_id BIGINT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
		manager_id BIGINT NULL REFERENCES users(id) ON DELETE SET NULL,
		email TEXT NOT NULL,
		name TEXT NOT NULL,
		bio TEXT NULL,
		status TEXT NOT NULL DEFAULT 'active',
		balance BIGINT NOT NULL DEFAULT 0,
		score DOUBLE PRECISION NULL,
		version BIGINT NOT NULL DEFAULT 1,
		metadata JSONB NULL,
		created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
		updated_at TIMESTAMPTZ NULL,
		deleted_at TIMESTAMPTZ NULL,
		CONSTRAINT uq_users_email UNIQUE (email)
	)`,

	`CREATE TABLE IF NOT EXISTS products (
		id BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
		tenant_id BIGINT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
		category_id BIGINT NULL REFERENCES categories(id) ON DELETE SET NULL,
		sku TEXT NOT NULL,
		name TEXT NOT NULL,
		price BIGINT NOT NULL,
		stock BIGINT NOT NULL DEFAULT 0,
		weight DOUBLE PRECISION NOT NULL DEFAULT 0,
		active BOOLEAN NOT NULL DEFAULT TRUE,
		attrs JSONB NULL,
		version BIGINT NOT NULL DEFAULT 1,
		created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
		CONSTRAINT uq_products_sku UNIQUE (sku),
		CONSTRAINT chk_products_price CHECK (price >= 0),
		CONSTRAINT chk_products_stock CHECK (stock >= 0)
	)`,

	`CREATE TABLE IF NOT EXISTS orders (
		id BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
		tenant_id BIGINT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
		user_id BIGINT NOT NULL REFERENCES users(id),
		order_no TEXT NOT NULL,
		status TEXT NOT NULL DEFAULT 'pending',
		total BIGINT NOT NULL DEFAULT 0,
		note TEXT NULL,
		placed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
		paid_at TIMESTAMPTZ NULL,
		CONSTRAINT uq_orders_order_no UNIQUE (order_no)
	)`,

	`CREATE TABLE IF NOT EXISTS order_items (
		id BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
		order_id BIGINT NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
		product_id BIGINT NOT NULL REFERENCES products(id),
		quantity BIGINT NOT NULL,
		unit_price BIGINT NOT NULL,
		CONSTRAINT uq_order_items_order_product UNIQUE (order_id, product_id),
		CONSTRAINT chk_order_items_qty CHECK (quantity > 0)
	)`,

	`CREATE TABLE IF NOT EXISTS ledger_entries (
		id BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
		tenant_id BIGINT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
		user_id BIGINT NOT NULL REFERENCES users(id),
		order_id BIGINT NULL REFERENCES orders(id) ON DELETE SET NULL,
		kind TEXT NOT NULL,
		amount BIGINT NOT NULL,
		balance_after BIGINT NOT NULL,
		reference TEXT NULL,
		created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	)`,

	`CREATE TABLE IF NOT EXISTS jobs (
		id BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
		queue TEXT NOT NULL DEFAULT 'default',
		status TEXT NOT NULL DEFAULT 'queued',
		priority BIGINT NOT NULL DEFAULT 0,
		attempts BIGINT NOT NULL DEFAULT 0,
		dedupe_key TEXT NULL,
		payload JSONB NULL,
		locked_by TEXT NULL,
		run_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
		locked_at TIMESTAMPTZ NULL,
		created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	)`,

	`CREATE UNIQUE INDEX IF NOT EXISTS idx_jobs_active_dedupe ON jobs (dedupe_key) WHERE status = 'queued'`,

	`CREATE TABLE IF NOT EXISTS audit_logs (
		id BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
		tenant_id BIGINT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
		user_id BIGINT NULL REFERENCES users(id) ON DELETE SET NULL,
		action TEXT NOT NULL,
		entity_type TEXT NOT NULL,
		entity_id BIGINT NOT NULL,
		detail JSONB NULL,
		created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	)`,

	`CREATE TABLE IF NOT EXISTS webhook_events (
		id BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
		tenant_id BIGINT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
		idempotency_key TEXT NOT NULL,
		provider TEXT NOT NULL,
		status TEXT NOT NULL DEFAULT 'received',
		payload JSONB NULL,
		attempts BIGINT NOT NULL DEFAULT 1,
		received_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
		processed_at TIMESTAMPTZ NULL,
		CONSTRAINT uq_webhook_events_idem UNIQUE (idempotency_key)
	)`,

	`CREATE TABLE IF NOT EXISTS auth.sessions (
		id BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
		user_id BIGINT NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
		token TEXT NOT NULL,
		ip_address TEXT NULL,
		user_agent TEXT NULL,
		expires_at TIMESTAMPTZ NOT NULL,
		revoked_at TIMESTAMPTZ NULL,
		created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
		CONSTRAINT uq_sessions_token UNIQUE (token)
	)`,
}

var mysqlDDL = []string{
	`CREATE TABLE IF NOT EXISTS tenants (
		id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
		slug VARCHAR(191) NOT NULL,
		name VARCHAR(255) NOT NULL,
		plan VARCHAR(64) NOT NULL DEFAULT 'free',
		active BOOLEAN NOT NULL DEFAULT TRUE,
		created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
		CONSTRAINT uq_tenants_slug UNIQUE (slug)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,

	`CREATE TABLE IF NOT EXISTS categories (
		id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
		tenant_id BIGINT NOT NULL,
		parent_id BIGINT NULL,
		slug VARCHAR(191) NOT NULL,
		name VARCHAR(255) NOT NULL,
		depth BIGINT NOT NULL DEFAULT 0,
		sort_order BIGINT NOT NULL DEFAULT 0,
		CONSTRAINT uq_categories_tenant_slug UNIQUE (tenant_id, slug),
		CONSTRAINT fk_categories_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE,
		CONSTRAINT fk_categories_parent FOREIGN KEY (parent_id) REFERENCES categories(id) ON DELETE SET NULL
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,

	`CREATE TABLE IF NOT EXISTS users (
		id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
		tenant_id BIGINT NOT NULL,
		manager_id BIGINT NULL,
		email VARCHAR(255) NOT NULL,
		name VARCHAR(255) NOT NULL,
		bio TEXT NULL,
		status VARCHAR(64) NOT NULL DEFAULT 'active',
		balance BIGINT NOT NULL DEFAULT 0,
		score DOUBLE NULL,
		version BIGINT NOT NULL DEFAULT 1,
		metadata JSON NULL,
		created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
		updated_at DATETIME(6) NULL,
		deleted_at DATETIME(6) NULL,
		CONSTRAINT uq_users_email UNIQUE (email),
		CONSTRAINT fk_users_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE,
		CONSTRAINT fk_users_manager FOREIGN KEY (manager_id) REFERENCES users(id) ON DELETE SET NULL
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,

	`CREATE TABLE IF NOT EXISTS products (
		id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
		tenant_id BIGINT NOT NULL,
		category_id BIGINT NULL,
		sku VARCHAR(191) NOT NULL,
		name VARCHAR(255) NOT NULL,
		price BIGINT NOT NULL,
		stock BIGINT NOT NULL DEFAULT 0,
		weight DOUBLE NOT NULL DEFAULT 0,
		active BOOLEAN NOT NULL DEFAULT TRUE,
		attrs JSON NULL,
		version BIGINT NOT NULL DEFAULT 1,
		created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
		CONSTRAINT uq_products_sku UNIQUE (sku),
		CONSTRAINT chk_products_price CHECK (price >= 0),
		CONSTRAINT chk_products_stock CHECK (stock >= 0),
		CONSTRAINT fk_products_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE,
		CONSTRAINT fk_products_category FOREIGN KEY (category_id) REFERENCES categories(id) ON DELETE SET NULL
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,

	`CREATE TABLE IF NOT EXISTS orders (
		id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
		tenant_id BIGINT NOT NULL,
		user_id BIGINT NOT NULL,
		order_no VARCHAR(191) NOT NULL,
		status VARCHAR(64) NOT NULL DEFAULT 'pending',
		total BIGINT NOT NULL DEFAULT 0,
		note TEXT NULL,
		placed_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
		paid_at DATETIME(6) NULL,
		CONSTRAINT uq_orders_order_no UNIQUE (order_no),
		CONSTRAINT fk_orders_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE,
		CONSTRAINT fk_orders_user FOREIGN KEY (user_id) REFERENCES users(id)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,

	`CREATE TABLE IF NOT EXISTS order_items (
		id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
		order_id BIGINT NOT NULL,
		product_id BIGINT NOT NULL,
		quantity BIGINT NOT NULL,
		unit_price BIGINT NOT NULL,
		CONSTRAINT uq_order_items_order_product UNIQUE (order_id, product_id),
		CONSTRAINT chk_order_items_qty CHECK (quantity > 0),
		CONSTRAINT fk_order_items_order FOREIGN KEY (order_id) REFERENCES orders(id) ON DELETE CASCADE,
		CONSTRAINT fk_order_items_product FOREIGN KEY (product_id) REFERENCES products(id)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,

	`CREATE TABLE IF NOT EXISTS ledger_entries (
		id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
		tenant_id BIGINT NOT NULL,
		user_id BIGINT NOT NULL,
		order_id BIGINT NULL,
		kind VARCHAR(64) NOT NULL,
		amount BIGINT NOT NULL,
		balance_after BIGINT NOT NULL,
		reference VARCHAR(255) NULL,
		created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
		CONSTRAINT fk_ledger_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE,
		CONSTRAINT fk_ledger_user FOREIGN KEY (user_id) REFERENCES users(id),
		CONSTRAINT fk_ledger_order FOREIGN KEY (order_id) REFERENCES orders(id) ON DELETE SET NULL
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,

	`CREATE TABLE IF NOT EXISTS jobs (
		id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
		queue VARCHAR(128) NOT NULL DEFAULT 'default',
		status VARCHAR(64) NOT NULL DEFAULT 'queued',
		priority BIGINT NOT NULL DEFAULT 0,
		attempts BIGINT NOT NULL DEFAULT 0,
		dedupe_key VARCHAR(255) NULL,
		payload JSON NULL,
		locked_by VARCHAR(255) NULL,
		run_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
		locked_at DATETIME(6) NULL,
		created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,

	`CREATE TABLE IF NOT EXISTS audit_logs (
		id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
		tenant_id BIGINT NOT NULL,
		user_id BIGINT NULL,
		action VARCHAR(128) NOT NULL,
		entity_type VARCHAR(128) NOT NULL,
		entity_id BIGINT NOT NULL,
		detail JSON NULL,
		created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
		CONSTRAINT fk_audit_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE,
		CONSTRAINT fk_audit_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE SET NULL
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,

	`CREATE TABLE IF NOT EXISTS webhook_events (
		id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
		tenant_id BIGINT NOT NULL,
		idempotency_key VARCHAR(255) NOT NULL,
		provider VARCHAR(128) NOT NULL,
		status VARCHAR(64) NOT NULL DEFAULT 'received',
		payload JSON NULL,
		attempts BIGINT NOT NULL DEFAULT 1,
		received_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
		processed_at DATETIME(6) NULL,
		CONSTRAINT uq_webhook_events_idem UNIQUE (idempotency_key),
		CONSTRAINT fk_webhook_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,

	`CREATE TABLE IF NOT EXISTS sessions (
		id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
		user_id BIGINT NOT NULL,
		token VARCHAR(255) NOT NULL,
		ip_address VARCHAR(64) NULL,
		user_agent TEXT NULL,
		expires_at DATETIME(6) NOT NULL,
		revoked_at DATETIME(6) NULL,
		created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
		CONSTRAINT uq_sessions_token UNIQUE (token),
		CONSTRAINT fk_sessions_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
}

var sqliteDDL = []string{
	`CREATE TABLE IF NOT EXISTS tenants (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		slug TEXT NOT NULL,
		name TEXT NOT NULL,
		plan TEXT NOT NULL DEFAULT 'free',
		active INTEGER NOT NULL DEFAULT 1,
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		CONSTRAINT uq_tenants_slug UNIQUE (slug)
	)`,

	`CREATE TABLE IF NOT EXISTS categories (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		tenant_id INTEGER NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
		parent_id INTEGER NULL REFERENCES categories(id) ON DELETE SET NULL,
		slug TEXT NOT NULL,
		name TEXT NOT NULL,
		depth INTEGER NOT NULL DEFAULT 0,
		sort_order INTEGER NOT NULL DEFAULT 0,
		CONSTRAINT uq_categories_tenant_slug UNIQUE (tenant_id, slug)
	)`,

	`CREATE TABLE IF NOT EXISTS users (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		tenant_id INTEGER NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
		manager_id INTEGER NULL REFERENCES users(id) ON DELETE SET NULL,
		email TEXT NOT NULL,
		name TEXT NOT NULL,
		bio TEXT NULL,
		status TEXT NOT NULL DEFAULT 'active',
		balance INTEGER NOT NULL DEFAULT 0,
		score REAL NULL,
		version INTEGER NOT NULL DEFAULT 1,
		metadata TEXT NULL,
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		updated_at DATETIME NULL,
		deleted_at DATETIME NULL,
		CONSTRAINT uq_users_email UNIQUE (email)
	)`,

	`CREATE TABLE IF NOT EXISTS products (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		tenant_id INTEGER NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
		category_id INTEGER NULL REFERENCES categories(id) ON DELETE SET NULL,
		sku TEXT NOT NULL,
		name TEXT NOT NULL,
		price INTEGER NOT NULL,
		stock INTEGER NOT NULL DEFAULT 0,
		weight REAL NOT NULL DEFAULT 0,
		active INTEGER NOT NULL DEFAULT 1,
		attrs TEXT NULL,
		version INTEGER NOT NULL DEFAULT 1,
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		CONSTRAINT uq_products_sku UNIQUE (sku),
		CONSTRAINT chk_products_price CHECK (price >= 0),
		CONSTRAINT chk_products_stock CHECK (stock >= 0)
	)`,

	`CREATE TABLE IF NOT EXISTS orders (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		tenant_id INTEGER NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
		user_id INTEGER NOT NULL REFERENCES users(id),
		order_no TEXT NOT NULL,
		status TEXT NOT NULL DEFAULT 'pending',
		total INTEGER NOT NULL DEFAULT 0,
		note TEXT NULL,
		placed_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		paid_at DATETIME NULL,
		CONSTRAINT uq_orders_order_no UNIQUE (order_no)
	)`,

	`CREATE TABLE IF NOT EXISTS order_items (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		order_id INTEGER NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
		product_id INTEGER NOT NULL REFERENCES products(id),
		quantity INTEGER NOT NULL,
		unit_price INTEGER NOT NULL,
		CONSTRAINT uq_order_items_order_product UNIQUE (order_id, product_id),
		CONSTRAINT chk_order_items_qty CHECK (quantity > 0)
	)`,

	`CREATE TABLE IF NOT EXISTS ledger_entries (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		tenant_id INTEGER NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
		user_id INTEGER NOT NULL REFERENCES users(id),
		order_id INTEGER NULL REFERENCES orders(id) ON DELETE SET NULL,
		kind TEXT NOT NULL,
		amount INTEGER NOT NULL,
		balance_after INTEGER NOT NULL,
		reference TEXT NULL,
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
	)`,

	`CREATE TABLE IF NOT EXISTS jobs (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		queue TEXT NOT NULL DEFAULT 'default',
		status TEXT NOT NULL DEFAULT 'queued',
		priority INTEGER NOT NULL DEFAULT 0,
		attempts INTEGER NOT NULL DEFAULT 0,
		dedupe_key TEXT NULL,
		payload TEXT NULL,
		locked_by TEXT NULL,
		run_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		locked_at DATETIME NULL,
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
	)`,

	`CREATE UNIQUE INDEX IF NOT EXISTS idx_jobs_active_dedupe ON jobs (dedupe_key) WHERE status = 'queued'`,

	`CREATE TABLE IF NOT EXISTS audit_logs (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		tenant_id INTEGER NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
		user_id INTEGER NULL REFERENCES users(id) ON DELETE SET NULL,
		action TEXT NOT NULL,
		entity_type TEXT NOT NULL,
		entity_id INTEGER NOT NULL,
		detail TEXT NULL,
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
	)`,

	`CREATE TABLE IF NOT EXISTS webhook_events (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		tenant_id INTEGER NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
		idempotency_key TEXT NOT NULL,
		provider TEXT NOT NULL,
		status TEXT NOT NULL DEFAULT 'received',
		payload TEXT NULL,
		attempts INTEGER NOT NULL DEFAULT 1,
		received_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		processed_at DATETIME NULL,
		CONSTRAINT uq_webhook_events_idem UNIQUE (idempotency_key)
	)`,

	`CREATE TABLE IF NOT EXISTS sessions (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		token TEXT NOT NULL,
		ip_address TEXT NULL,
		user_agent TEXT NULL,
		expires_at DATETIME NOT NULL,
		revoked_at DATETIME NULL,
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		CONSTRAINT uq_sessions_token UNIQUE (token)
	)`,
}
