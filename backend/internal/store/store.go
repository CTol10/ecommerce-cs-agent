package store

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

// Store 是 SQLite repository 聚合入口。
type Store struct {
	db *sql.DB
}

const timeLayout = time.RFC3339Nano

// Open 打开（必要时创建）SQLite 数据库，建表并幂等灌入种子数据。
func Open(path string) (*Store, error) {
	dsn := "file:" + filepath.ToSlash(path) + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// SQLite 写入串行化，单连接可避免同进程内的锁竞争。
	db.SetMaxOpenConns(1)

	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := s.seed(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// Close 关闭数据库。
func (s *Store) Close() error {
	return s.db.Close()
}

var schema = []string{
	`CREATE TABLE IF NOT EXISTS customers (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		email TEXT NOT NULL,
		phone TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS products (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		sku TEXT NOT NULL UNIQUE,
		name TEXT NOT NULL,
		description TEXT NOT NULL DEFAULT '',
		price_cents INTEGER NOT NULL,
		stock INTEGER NOT NULL,
		spec TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE TABLE IF NOT EXISTS orders (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		order_no TEXT NOT NULL UNIQUE,
		customer_id INTEGER NOT NULL REFERENCES customers(id),
		status TEXT NOT NULL,
		total_cents INTEGER NOT NULL,
		created_at TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS order_items (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		order_id INTEGER NOT NULL REFERENCES orders(id),
		product_id INTEGER NOT NULL REFERENCES products(id),
		qty INTEGER NOT NULL,
		unit_price_cents INTEGER NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS conversations (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		customer_id INTEGER NOT NULL REFERENCES customers(id),
		status TEXT NOT NULL DEFAULT 'open',
		created_at TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS conversation_targets (
		conversation_id INTEGER PRIMARY KEY REFERENCES conversations(id),
		target_order_no TEXT NOT NULL DEFAULT '',
		pending_order_no TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS messages (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		conversation_id INTEGER NOT NULL REFERENCES conversations(id),
		role TEXT NOT NULL,
		content TEXT NOT NULL,
		created_at TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS refunds (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		order_id INTEGER NOT NULL REFERENCES orders(id),
		customer_id INTEGER NOT NULL REFERENCES customers(id),
		reason TEXT NOT NULL,
		status TEXT NOT NULL,
		reject_reason TEXT NOT NULL DEFAULT '',
		decided_by TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL,
		decided_at TEXT
	)`,
	// 幂等兜底：同一订单最多一张待审批退款单。
	`CREATE UNIQUE INDEX IF NOT EXISTS idx_refunds_one_pending
		ON refunds(order_id) WHERE status = 'pending_approval'`,
	`CREATE TABLE IF NOT EXISTS agent_traces (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		trace_id TEXT NOT NULL UNIQUE,
		conversation_id INTEGER NOT NULL REFERENCES conversations(id),
		customer_message_id INTEGER NOT NULL REFERENCES messages(id),
		prompt_fingerprint TEXT NOT NULL DEFAULT '',
		model TEXT NOT NULL DEFAULT '',
		reply_message_id INTEGER,
		error TEXT NOT NULL DEFAULT '',
		started_at TEXT NOT NULL,
		ended_at TEXT NOT NULL,
		duration_ms INTEGER NOT NULL DEFAULT 0
	)`,
	`CREATE TABLE IF NOT EXISTS agent_trace_steps (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		trace_id INTEGER NOT NULL REFERENCES agent_traces(id),
		step_no INTEGER NOT NULL,
		tool_name TEXT NOT NULL,
		tool_args TEXT NOT NULL,
		tool_result TEXT NOT NULL,
		duration_ms INTEGER NOT NULL DEFAULT 0
	)`,
}

func (s *Store) migrate() error {
	for _, stmt := range schema {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	return nil
}

type seedCustomer struct {
	id               int64
	name, email, pho string
}

type seedProduct struct {
	id         int64
	sku        string
	name       string
	desc       string
	priceCents int64
	stock      int
	spec       string
}

type seedOrder struct {
	id, customerID int64
	orderNo        string
	status         string
	totalCents     int64
	createdAt      string
}

type seedItem struct {
	orderID, productID int64
	qty                int
	unitPriceCents     int64
}

var (
	seedCustomers = []seedCustomer{
		{1, "张小满", "xiaoman@example.com", "13800000001"},
		{2, "李明", "liming@example.com", "13800000002"},
		{3, "王芳", "wangfang@example.com", "13800000003"},
	}
	seedProducts = []seedProduct{
		{1, "SKU-TS-001", "纯棉基础T恤", "100% 精梳棉，日常百搭。", 9900, 120, "白色/M"},
		{2, "SKU-JK-002", "轻量防风夹克", "防泼水面料，可收纳。", 29900, 40, "黑色/L"},
		{3, "SKU-SN-003", "透气跑鞋", "轻量缓震，适合日常慢跑。", 45900, 25, "灰白/42"},
		{4, "SKU-BG-004", "通勤双肩包", "15 英寸电脑仓，防泼水。", 18900, 60, "深蓝/20L"},
		{5, "SKU-CP-005", "保温水杯", "316 不锈钢，保温 12 小时。", 7900, 200, "米白/500ml"},
	}
	seedOrders = []seedOrder{
		{1001, 1, "ORD-1001", "paid", 9900, "2026-11-20T09:00:00Z"},
		{1002, 1, "ORD-1002", "shipped", 29900, "2026-11-18T09:00:00Z"},
		{2001, 2, "ORD-2001", "pending", 45900, "2026-12-01T09:00:00Z"},
		{2002, 2, "ORD-2002", "paid", 18900, "2026-11-25T09:00:00Z"},
		{3001, 3, "ORD-3001", "completed", 7900, "2026-10-10T09:00:00Z"},
		{3002, 3, "ORD-3002", "delivered", 26800, "2026-11-05T09:00:00Z"},
		{3003, 3, "ORD-3003", "refunded", 9900, "2026-09-01T09:00:00Z"},
	}
	seedItems = []seedItem{
		{1001, 1, 1, 9900},
		{1002, 2, 1, 29900},
		{2001, 3, 1, 45900},
		{2002, 4, 1, 18900},
		{3001, 5, 1, 7900},
		{3002, 4, 1, 18900},
		{3002, 5, 1, 7900},
		{3003, 1, 1, 9900},
	}
)

// seed 幂等灌入演示数据：重复启动不会重复插入，也不会覆盖用户数据。
func (s *Store) seed() error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("seed begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	for _, c := range seedCustomers {
		if _, err := tx.Exec(
			`INSERT OR IGNORE INTO customers (id, name, email, phone) VALUES (?, ?, ?, ?)`,
			c.id, c.name, c.email, c.pho,
		); err != nil {
			return fmt.Errorf("seed customer %d: %w", c.id, err)
		}
	}
	for _, p := range seedProducts {
		if _, err := tx.Exec(
			`INSERT OR IGNORE INTO products (id, sku, name, description, price_cents, stock, spec)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			p.id, p.sku, p.name, p.desc, p.priceCents, p.stock, p.spec,
		); err != nil {
			return fmt.Errorf("seed product %d: %w", p.id, err)
		}
	}
	for _, o := range seedOrders {
		if _, err := tx.Exec(
			`INSERT OR IGNORE INTO orders (id, order_no, customer_id, status, total_cents, created_at)
			 VALUES (?, ?, ?, ?, ?, ?)`,
			o.id, o.orderNo, o.customerID, o.status, o.totalCents, o.createdAt,
		); err != nil {
			return fmt.Errorf("seed order %d: %w", o.id, err)
		}
	}
	for i, it := range seedItems {
		if _, err := tx.Exec(
			`INSERT INTO order_items (order_id, product_id, qty, unit_price_cents)
			 SELECT ?, ?, ?, ? WHERE NOT EXISTS (
				SELECT 1 FROM order_items WHERE order_id = ? AND product_id = ?
			 )`,
			it.orderID, it.productID, it.qty, it.unitPriceCents, it.orderID, it.productID,
		); err != nil {
			return fmt.Errorf("seed order item %d: %w", i, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("seed commit: %w", err)
	}
	return nil
}
