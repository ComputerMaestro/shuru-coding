package persistence

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"sync"
	"testing"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"shuru/internal/domain"
	"shuru/internal/infrastructure/database"
)

// Integration tests run against a real Postgres pointed to by
// TEST_DATABASE_DSN and are skipped when it is unset. Every test starts from
// empty tables, so never point it at a database whose data you need.

var (
	migrateOnce sync.Once
	migrateErr  error
)

func testDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN not set; skipping integration test")
	}

	migrateOnce.Do(func() { migrateErr = database.Migrate(dsn) })
	if migrateErr != nil {
		t.Fatalf("migrate: %v", migrateErr)
	}

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: gormlogger.Discard})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = database.Close(db) })

	mustExec(t, db, `TRUNCATE ledger_entries, transactions, wallets, users RESTART IDENTITY CASCADE`)
	mustExec(t, db, `INSERT INTO users (id, name, email) VALUES (1, 'a', 'a@x.io'), (2, 'b', 'b@x.io')`)
	return db
}

func mustExec(t *testing.T, db *gorm.DB, sql string, args ...any) {
	t.Helper()
	if err := db.Exec(sql, args...).Error; err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}

func newKey(t *testing.T) string {
	t.Helper()
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		t.Fatalf("rand: %v", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// fixture bundles the repositories used by the integration tests.
type fixture struct {
	db      *gorm.DB
	wallets *walletRepository
	txns    *transactionRepository
	ledger  *ledgerRepository
}

func newFixture(t *testing.T) fixture {
	db := testDB(t)
	return fixture{
		db:      db,
		wallets: &walletRepository{db: db},
		txns:    &transactionRepository{db: db},
		ledger:  &ledgerRepository{db: db},
	}
}

func (f fixture) wallet(t *testing.T, userID, balance int64) domain.Wallet {
	t.Helper()
	w, err := f.wallets.Create(context.Background(), userID)
	if err != nil {
		t.Fatalf("create wallet: %v", err)
	}
	if balance > 0 {
		mustExec(t, f.db, `UPDATE wallets SET balance = ? WHERE id = ?`, balance, w.ID)
		w.Balance = balance
	}
	return w
}

// pending records a PENDING transaction of typ between from and to (0 = none).
func (f fixture) pending(t *testing.T, typ domain.TransactionType, from, to, amount int64) domain.Transaction {
	t.Helper()
	txn := domain.Transaction{CreatedBy: 1, Type: typ, Amount: amount, IdempotencyKey: newKey(t)}
	if from != 0 {
		txn.FromWalletID = &from
	}
	if to != 0 {
		txn.ToWalletID = &to
	}
	if err := f.txns.Create(context.Background(), &txn); err != nil {
		t.Fatalf("create transaction: %v", err)
	}
	return txn
}

func (f fixture) balance(t *testing.T, walletID int64) int64 {
	t.Helper()
	w, err := f.wallets.GetByID(context.Background(), walletID)
	if err != nil {
		t.Fatalf("get wallet: %v", err)
	}
	return w.Balance
}

func (f fixture) status(t *testing.T, key string) domain.TransactionStatus {
	t.Helper()
	txn, err := f.txns.GetByIdempotencyKey(context.Background(), key)
	if err != nil {
		t.Fatalf("get transaction: %v", err)
	}
	return txn.Status
}

func (f fixture) ledgerCount(t *testing.T, txnID int64) int64 {
	t.Helper()
	var n int64
	if err := f.db.Model(&ledgerEntryModel{}).Where("transaction_id = ?", txnID).Count(&n).Error; err != nil {
		t.Fatalf("count ledger: %v", err)
	}
	return n
}
