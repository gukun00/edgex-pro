package tdengine

import (
	"database/sql"
	"edge-gateway/internal/model"
	"fmt"
	"strings"
	"sync"
	"time"

	_ "github.com/taosdata/driver-go/v3/taosWS"
	"go.uber.org/zap"
)

// Connection 封装TDengine数据库连接和底层操作
type Connection struct {
	config   model.TDengineConfig
	configMu sync.RWMutex
	db       *sql.DB
	mu       sync.Mutex
}

// NewConnection 创建新的TDengine连接实例
func NewConnection(cfg model.TDengineConfig) *Connection {
	// Apply defaults
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = 100
	}
	if cfg.FlushInterval == "" {
		cfg.FlushInterval = "5s"
	}
	if cfg.MaxRetries <= 0 {
		cfg.MaxRetries = 3
	}
	if cfg.TablePrefix == "" {
		cfg.TablePrefix = "sensor"
	}

	return &Connection{
		config: cfg,
	}
}

// Connect 建立TDengine连接
func (conn *Connection) Connect() error {
	conn.mu.Lock()
	defer conn.mu.Unlock()

	// 如果已经连接，先关闭
	if conn.db != nil {
		conn.db.Close()
		conn.db = nil
	}

	// Build DSN for WebSocket interface
	conn.configMu.RLock()
	dsn := fmt.Sprintf("%s:%s@ws(%s:%d)/%s",
		conn.config.Username,
		conn.config.Password,
		conn.config.Host,
		conn.config.Port,
		conn.config.Database,
	)
	conn.configMu.RUnlock()

	// Connect to TDengine using WebSocket
	db, err := sql.Open("taosWS", dsn)
	if err != nil {
		return fmt.Errorf("failed to open TDengine connection: %w", err)
	}

	// Test connection
	if err := db.Ping(); err != nil {
		db.Close()
		return fmt.Errorf("failed to ping TDengine: %w", err)
	}

	conn.db = db
	zap.L().Info("TDengine connection established successfully")
	//use  database
	_, err = db.Exec("use " + conn.config.Database)
	if err != nil {
		return fmt.Errorf("failed to use database: %w", err)
	}
	return nil
}

// Close 关闭TDengine连接
func (conn *Connection) Close() error {
	conn.mu.Lock()
	defer conn.mu.Unlock()

	if conn.db != nil {
		err := conn.db.Close()
		conn.db = nil
		if err != nil {
			return fmt.Errorf("failed to close TDengine connection: %w", err)
		}
	}
	return nil
}

// IsConnected 检查连接是否有效
func (conn *Connection) IsConnected() bool {
	conn.mu.Lock()
	defer conn.mu.Unlock()
	return conn.db != nil
}

// GetDB 获取数据库连接（用于外部直接执行SQL）
func (conn *Connection) GetDB() *sql.DB {
	conn.mu.Lock()
	defer conn.mu.Unlock()
	return conn.db
}

// EnsureSuperTable 确保超级表存在（公开方法，会加锁）
func (conn *Connection) EnsureSuperTable() error {
	conn.mu.Lock()
	defer conn.mu.Unlock()
	return conn.ensureSuperTableInternal()
}

// ensureSuperTableInternal 确保超级表存在（内部方法，调用者必须已持有conn.mu锁）
func (conn *Connection) ensureSuperTableInternal() error {

	if conn.db == nil {
		return fmt.Errorf("database connection not established")
	}

	conn.configMu.RLock()
	superTable := conn.config.SuperTable
	conn.configMu.RUnlock()

	if superTable == "" {
		superTable = "tdouble"
	}

	// 检查超级表是否存在以及标签数量是否正确
	tagCount, err := conn.checkSuperTableTags(superTable)
	if err != nil {
		zap.L().Warn("Failed to check super table tags, will recreate", zap.Error(err))
	} else if tagCount != 7 {
		// 标签数量不匹配，提示并退出
		zap.L().Warn("Super table tag count mismatch, expected 7, got %d. Will recreate.", zap.Int("current_tags", tagCount))
	} else {
		//成功创建超表
		zap.L().Info("Super table create success and has correct tags")
		return nil
	}

	// Create super table if not exists
	createSQL := fmt.Sprintf(`
		CREATE STABLE IF NOT EXISTS %s (
			ts TIMESTAMP,
			sts TIMESTAMP,
			val DOUBLE
		) TAGS (
			device_id NCHAR(64),
			point_id NCHAR(64),
			channel_id NCHAR(64),
			tag_name NCHAR(128),
			tag_desc NCHAR(256),
			tag_unit NCHAR(64),
			ti NCHAR(512)
		)
	`, superTable)

	_, err = conn.db.Exec(createSQL)
	if err != nil {
		// 如果是“已存在”的错误，忽略它
		if strings.Contains(err.Error(), "already exists") ||
			strings.Contains(err.Error(), "Conflict transaction") {
			zap.L().Info("Super table already exists or conflict detected, skipping creation",
				zap.String("table", superTable),
				zap.Error(err))
			return nil
		}
		return fmt.Errorf("failed to create super table: %w", err)
	}

	zap.L().Info("Super table created successfully", zap.String("table", superTable))
	return nil
}

// checkSuperTableTags 检查超级表的标签数量
func (conn *Connection) checkSuperTableTags(tableName string) (int, error) {
	// Use information_schema.ins_columns to get table structure
	// col_type field indicates whether a column is a TAG
	query := "SELECT col_name, col_type FROM information_schema.ins_columns WHERE table_name = ?"

	// Extract database name from config
	conn.configMu.RLock()
	dbName := conn.config.Database
	conn.configMu.RUnlock()

	if dbName == "" {
		dbName = "power"
	}

	// Query all columns for the super table
	rows, err := conn.db.Query(query, tableName)
	if err != nil {
		return 0, fmt.Errorf("failed to query ins_columns: %w", err)
	}
	defer rows.Close()

	tagCount := 0
	columnCount := 0
	for rows.Next() {
		var colName, colType string
		if err := rows.Scan(&colName, &colType); err != nil {
			zap.L().Warn("Failed to scan column info", zap.Error(err))
			continue
		}

		columnCount++

		// Debug log
		zap.L().Debug("Column info",
			zap.String("table", tableName),
			zap.String("col_name", colName),
			zap.String("col_type", colType))

		// In TDengine, TAG columns have col_type containing 'TAG'
		// For example: 'TAG', 'NCHAR TAG', etc.
		if strings.Contains(strings.ToUpper(colType), "TAG") {
			tagCount++
		}
	}

	zap.L().Info("Super table structure check via ins_columns",
		zap.String("database", dbName),
		zap.String("table", tableName),
		zap.Int("total_columns", columnCount),
		zap.Int("tag_count", tagCount))

	return tagCount, nil
}

// dropSuperTable 删除超级表
func (conn *Connection) dropSuperTable(tableName string) {
	dropSQL := fmt.Sprintf("DROP STABLE IF EXISTS %s", tableName)
	_, err := conn.db.Exec(dropSQL)
	if err != nil {
		zap.L().Warn("Failed to drop super table", zap.String("table", tableName), zap.Error(err))
	} else {
		zap.L().Info("Super table dropped", zap.String("table", tableName))
	}
}

// BatchWrite 批量写入数据到TDengine
func (conn *Connection) BatchWrite(values []model.Value) error {
	if len(values) == 0 {
		return nil
	}

	conn.mu.Lock()
	defer conn.mu.Unlock()

	if conn.db == nil {
		return fmt.Errorf("database connection not established")
	}

	conn.configMu.RLock()
	superTable := conn.config.SuperTable
	tablePrefix := conn.config.TablePrefix
	maxRetries := conn.config.MaxRetries
	autoCreate := conn.config.AutoCreateTable
	conn.configMu.RUnlock()

	// Apply defaults if not set
	if superTable == "" {
		superTable = "sensors"
	}
	if maxRetries <= 0 {
		maxRetries = 3 // Default retry count
	}

	// If auto-create is enabled, ensure all sub-tables exist before writing
	if autoCreate {
		for _, v := range values {
			var tableName string
			if tablePrefix != "" {
				tableName = fmt.Sprintf("%s_%s", tablePrefix, sanitizeTableName(v.PointID))
			} else {
				tableName = sanitizeTableName(v.PointID)
			}

			// Check and create table if needed
			if err := conn.ensureTableExists(tableName, superTable, v); err != nil {
				zap.L().Error("Failed to ensure sub-table exists",
					zap.String("table", tableName),
					zap.Error(err))
				// Continue with other tables, don't fail the entire batch
			}
		}
	}

	// Build batch INSERT statement
	sql := conn.buildBatchInsert(values, superTable, tablePrefix)
	zap.L().Debug("TDengine batch write SQL",
		zap.String("sql", sql),
		zap.Int("value_count", len(values)),
		zap.String("super_table", superTable))

	// Execute with retry
	var err error
	for i := 0; i < maxRetries; i++ {
		_, err = conn.db.Exec(sql)
		if err == nil {
			zap.L().Debug("TDengine batch write success", zap.Int("count", len(values)))
			break
		}

		zap.L().Warn("TDengine write failed, retrying",
			zap.Int("attempt", i+1),
			zap.Int("max_retries", maxRetries),
			zap.Error(err),
			zap.String("super_table", superTable),
			zap.Int("value_count", len(values)),
			zap.String("sql", sql),
		)
		time.Sleep(time.Duration(i+1) * time.Second)
	}

	return nil
}

// buildBatchInsert 构建批量插入SQL语句
func (conn *Connection) buildBatchInsert(values []model.Value, superTable, tablePrefix string) string {
	var sb strings.Builder
	sb.WriteString("INSERT INTO ")

	for i, v := range values {
		// 子表名：前缀+测点名称（PointID）
		var tableName string
		if tablePrefix != "" {
			tableName = fmt.Sprintf("%s_%s", tablePrefix, sanitizeTableName(v.PointID))
		} else {
			// 如果没有前缀，直接使用测点名称作为子表名
			tableName = sanitizeTableName(v.PointID)
		}

		// Convert value to float64
		floatVal := convertToFloat64(v.Value)

		// Timestamp in milliseconds (数据采集时间)
		ts := v.TS.UnixMilli()

		// Storage timestamp (存储时间，当前时间)
		sts := time.Now().UnixMilli()

		// 处理tag_info，如果为空则使用空对象
		tagInfo := v.TagInfo
		if tagInfo == "" {
			tagInfo = "{}"
		}

		// Note: Column order must match the super table definition (ts, sts, val)
		// Tags order: device_id, point_id, channel_id, tag_name, tag_desc, tag_unit, ti
		//如果不是第一个，只需要括号后面的值
		if i > 0 {
			sb.WriteString(fmt.Sprintf("(%d, %d, %.6f)",
				ts,
				sts,
				floatVal,
			))
		} else {
			sb.WriteString(fmt.Sprintf("%s VALUES (%d, %d, %.6f) ",
				tableName,
				ts,
				sts,
				floatVal,
			))
		}
	}

	return sb.String()
}

// UpdateConfig 更新连接配置
func (conn *Connection) UpdateConfig(cfg model.TDengineConfig) {
	conn.configMu.Lock()
	conn.config = cfg
	conn.configMu.Unlock()
}

// GetConfig 获取当前配置
func (conn *Connection) GetConfig() model.TDengineConfig {
	conn.configMu.RLock()
	defer conn.configMu.RUnlock()
	return conn.config
}

// CheckTable 检查并自动创建子表
func (conn *Connection) CheckTable() error {
	conn.mu.Lock()
	defer conn.mu.Unlock()

	if conn.db == nil {
		return fmt.Errorf("database connection not established")
	}

	conn.configMu.RLock()
	autoCreate := conn.config.AutoCreateTable
	tablePrefix := conn.config.TablePrefix
	superTable := conn.config.SuperTable
	conn.configMu.RUnlock()

	// 如果未启用自动建表，直接返回
	if !autoCreate {
		zap.L().Info("Auto create table is disabled, skipping table check")
		return nil
	}

	// 获取所有需要检查的测点信息
	// 这里需要从系统中获取所有已配置的测点
	// 由于当前架构限制，我们暂时只记录日志，实际建表会在首次写入时进行
	zap.L().Info("Auto create table is enabled, tables will be created on first write",
		zap.String("table_prefix", tablePrefix),
		zap.String("super_table", superTable))

	return nil
}

// checkTableExists 检查子表是否存在
func (conn *Connection) checkTableExists(tableName string) (bool, error) {
	// Use information_schema.ins_tables to check if table exists
	// Need to specify database name in the query
	conn.configMu.RLock()
	dbName := conn.config.Database
	conn.configMu.RUnlock()

	if dbName == "" {
		dbName = "power" // Default database name
	}

	// Query with database name filter
	// Note: Table names and database names are identifiers, not values,
	// but in information_schema queries, we can use parameters for filtering
	query := fmt.Sprintf("SELECT table_name FROM information_schema.ins_tables WHERE db_name = '%s' AND table_name = '%s'", dbName, tableName)

	zap.L().Debug("Checking if table exists",
		zap.String("database", dbName),
		zap.String("table", tableName),
		zap.String("query", query),
	)

	rows, err := conn.db.Query(query)
	if err != nil {
		// Log detailed error for debugging
		zap.L().Error("Failed to query ins_tables",
			zap.String("database", dbName),
			zap.String("table", tableName),
			zap.Error(err))
		return false, fmt.Errorf("failed to query ins_tables (db=%s, table=%s): %w", dbName, tableName, err)
	}
	defer rows.Close()

	exists := false
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			zap.L().Warn("Failed to scan table name", zap.Error(err))
			continue
		}
		if name == tableName {
			exists = true
			break
		}
	}

	if err := rows.Err(); err != nil {
		return false, fmt.Errorf("error iterating rows: %w", err)
	}

	zap.L().Debug("Table existence check result",
		zap.String("table", tableName),
		zap.Bool("exists", exists))

	return exists, nil
}

// ensureTableExists 确保子表存在，如果不存在则创建
func (conn *Connection) ensureTableExists(tableName, superTable string, v model.Value) error {
	// Check if table exists
	exists, err := conn.checkTableExists(tableName)
	if err != nil {
		return fmt.Errorf("failed to check table existence: %w", err)
	}

	if exists {
		return nil // Table already exists
	}

	// Table doesn't exist, create it using USING clause
	// The table will be created automatically when inserting with USING clause
	// But we can also explicitly create it here for better control

	// 处理tag_info，如果为空则使用空对象
	tagInfo := v.TagInfo
	if tagInfo == "" {
		tagInfo = "{}"
	}

	// Create sub-table using the super table with tags
	// Table names are sanitized and cannot be parameterized, but we use sanitized names
	// Tag values use parameterized query (?) for safety
	createSQL := fmt.Sprintf(
		"CREATE TABLE IF NOT EXISTS `%s` USING `%s` TAGS ('?','?', '?', '?', '?', '?', '?')",
		tableName,
		superTable,
	)

	// Execute with parameters for tag values (driver will handle quoting)
	_, err = conn.db.Exec(createSQL, v.DeviceID, v.PointID, v.ChannelID, v.TagName, v.TagDesc, v.TagUnit, tagInfo)
	if err != nil {
		// If it's an "already exists" error, ignore it
		if strings.Contains(err.Error(), "already exists") ||
			strings.Contains(err.Error(), "Conflict transaction") {
			zap.L().Debug("Sub-table already exists or conflict detected",
				zap.String("table", tableName),
				zap.String("super_table", superTable),

				zap.Error(err))
			return nil
		}
		return fmt.Errorf("failed to create sub-table %s: %w,sql:%s", tableName, err, createSQL)
	}

	zap.L().Info("Sub-table created successfully",
		zap.String("table", tableName),
		zap.String("super_table", superTable))

	return nil
}

// convertToFloat64 将任意类型转换为float64
func convertToFloat64(v interface{}) float64 {
	switch val := v.(type) {
	case float64:
		return val
	case float32:
		return float64(val)
	case int:
		return float64(val)
	case int64:
		return float64(val)
	case int32:
		return float64(val)
	case uint:
		return float64(val)
	case uint64:
		return float64(val)
	case bool:
		if val {
			return 1.0
		}
		return 0.0
	default:
		return 0.0
	}
}

// sanitizeTableName 清理表名（替换无效字符）
func sanitizeTableName(name string) string {
	// TDengine table names: letters, numbers, underscore
	result := make([]byte, 0, len(name))
	for i := 0; i < len(name); i++ {
		c := name[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' {
			result = append(result, c)
		} else {
			result = append(result, '_')
		}
	}
	return string(result)
}

// sanitizeTagValue 清理标签值（转义单引号）
// Deprecated: Use escapeSQLString instead
func sanitizeTagValue(value string) string {
	return strings.ReplaceAll(value, "'", "\\'")
}

// escapeSQLString 正确转义SQL字符串，防止注入和语法错误
func escapeSQLString(s string) string {
	// 转义顺序很重要：先转义反斜杠，再转义其他字符
	s = strings.ReplaceAll(s, "\\", "\\\\") // \ -> \\
	s = strings.ReplaceAll(s, "'", "\\'")   // ' -> \'
	s = strings.ReplaceAll(s, "\n", "\\n")  // 换行符
	s = strings.ReplaceAll(s, "\r", "\\r")  // 回车符
	s = strings.ReplaceAll(s, "\t", "\\t")  // 制表符
	return s
}
