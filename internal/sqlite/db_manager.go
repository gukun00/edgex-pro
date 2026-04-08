package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	_ "modernc.org/sqlite"
	"os"
	"path/filepath"
	"runtime"
	"sync"
)

var (
	instance *DBManager
	once     sync.Once
)

type DBManager struct {
	db *sql.DB
	mu sync.RWMutex
}

func GetDBManager() (*DBManager, error) {
	var initErr error
	once.Do(func() {
		_, currentFile, _, _ := runtime.Caller(0)
		projectRoot := filepath.Join(filepath.Dir(currentFile), "..", "..")
		dbPath := filepath.Join(projectRoot, "data", "edgex_channel.db")

		if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
			initErr = fmt.Errorf("创建数据目录失败: %w", err)
			return
		}

		db, err := sql.Open("sqlite", dbPath)
		if err != nil {
			initErr = fmt.Errorf("连接数据库失败: %w", err)
			return
		}

		if err := db.PingContext(context.Background()); err != nil {
			initErr = fmt.Errorf("验证数据库连接失败: %w", err)
			return
		}

		db.SetMaxOpenConns(1)
		db.SetMaxIdleConns(1)
		db.SetConnMaxLifetime(0)

		instance = &DBManager{db: db}
		log.Printf("SQLite 数据库管理器初始化成功: %s", dbPath)
	})

	if initErr != nil {
		return nil, initErr
	}
	return instance, nil
}

func (m *DBManager) GetDB() *sql.DB {
	return m.db
}

func (m *DBManager) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.db != nil {
		return m.db.Close()
	}
	return nil
}

func (m *DBManager) ExecuteInTransaction(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("开始事务失败: %w", err)
	}

	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	if err := fn(tx); err != nil {
		tx.Rollback()
		return fmt.Errorf("事务执行失败: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("提交事务失败: %w", err)
	}

	return nil
}
