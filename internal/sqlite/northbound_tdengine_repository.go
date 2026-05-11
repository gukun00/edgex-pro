package sqlite

import (
	"context"
	"database/sql"
	"edge-gateway/internal/model"
	"encoding/json"
	"fmt"
	"time"
)

// NorthboundTDengineRepository TDengine配置仓储接口
type NorthboundTDengineRepository interface {
	GetAll(ctx context.Context) ([]model.TDengineConfig, error)
	GetByID(ctx context.Context, id string) (*model.TDengineConfig, error)
	Create(ctx context.Context, config model.TDengineConfig) error
	Update(ctx context.Context, config model.TDengineConfig) error
	Delete(ctx context.Context, id string) error
}

type northboundTDengineRepository struct {
	db *sql.DB
}

func NewNorthboundTDengineRepository() (NorthboundTDengineRepository, error) {
	manager, err := GetDBManager()
	if err != nil {
		return nil, err
	}
	return &northboundTDengineRepository{db: manager.GetDB()}, nil
}

// tdengineRow 数据库行结构
type tdengineRow struct {
	ID              string
	Name            string
	Enable          bool
	Host            string
	Port            int
	Username        string
	Password        string
	Database        string
	SuperTable      string
	TablePrefix     string
	AutoCreateTable sql.NullBool
	BatchSize       int
	FlushInterval   string
	MaxRetries      int
	DevicesConfig   sql.NullString
	CreateTime      string
	UpdateTime      string
}

// toModel 转换为模型
func (r *tdengineRow) toModel() model.TDengineConfig {
	config := model.TDengineConfig{
		ID:              r.ID,
		Name:            r.Name,
		Enable:          r.Enable,
		Host:            r.Host,
		Port:            r.Port,
		Username:        r.Username,
		Password:        r.Password,
		Database:        r.Database,
		SuperTable:      r.SuperTable,
		TablePrefix:     r.TablePrefix,
		AutoCreateTable: r.AutoCreateTable.Bool, // 如果为 NULL，默认为 false
		BatchSize:       r.BatchSize,
		FlushInterval:   r.FlushInterval,
		MaxRetries:      r.MaxRetries,
		DeviceIds:       make(map[string]bool),
	}

	// 解析设备配置 JSON
	if r.DevicesConfig.Valid && r.DevicesConfig.String != "" {
		json.Unmarshal([]byte(r.DevicesConfig.String), &config.DeviceIds)
	}

	return config
}

// modelToRow 模型转换为数据库行
func modelToTDengineRow(config model.TDengineConfig) *tdengineRow {
	row := &tdengineRow{
		ID:              config.ID,
		Name:            config.Name,
		Enable:          config.Enable,
		Host:            config.Host,
		Port:            config.Port,
		Username:        config.Username,
		Password:        config.Password,
		Database:        config.Database,
		SuperTable:      config.SuperTable,
		TablePrefix:     config.TablePrefix,
		AutoCreateTable: sql.NullBool{Bool: config.AutoCreateTable, Valid: true},
		BatchSize:       config.BatchSize,
		FlushInterval:   config.FlushInterval,
		MaxRetries:      config.MaxRetries,
		CreateTime:      time.Now().Format("2006-01-02 15:04:05"),
		UpdateTime:      time.Now().Format("2006-01-02 15:04:05"),
	}

	// 序列化设备配置 JSON
	if len(config.DeviceIds) > 0 {
		devicesJSON, _ := json.Marshal(config.DeviceIds)
		row.DevicesConfig = sql.NullString{String: string(devicesJSON), Valid: true}
	}

	return row
}

func (r *northboundTDengineRepository) GetAll(ctx context.Context) ([]model.TDengineConfig, error) {
	query := `SELECT id, name, enable, host, port, username, password, database, 
		super_table, table_prefix, auto_create_table, batch_size, flush_interval, max_retries, 
		devices_config, create_time, update_time 
		FROM northbound_tdengine ORDER BY id`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("查询TDengine配置列表失败: %w", err)
	}
	defer rows.Close()

	var configs []model.TDengineConfig
	for rows.Next() {
		var row tdengineRow
		if err := rows.Scan(
			&row.ID, &row.Name, &row.Enable, &row.Host, &row.Port,
			&row.Username, &row.Password, &row.Database,
			&row.SuperTable, &row.TablePrefix, &row.AutoCreateTable, &row.BatchSize,
			&row.FlushInterval, &row.MaxRetries, &row.DevicesConfig,
			&row.CreateTime, &row.UpdateTime,
		); err != nil {
			return nil, fmt.Errorf("扫描TDengine配置行失败: %w", err)
		}
		configs = append(configs, row.toModel())
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("遍历TDengine配置列表失败: %w", err)
	}

	return configs, nil
}

func (r *northboundTDengineRepository) GetByID(ctx context.Context, id string) (*model.TDengineConfig, error) {
	query := `SELECT id, name, enable, host, port, username, password, database, 
		super_table, table_prefix, auto_create_table, batch_size, flush_interval, max_retries, 
		devices_config, create_time, update_time 
		FROM northbound_tdengine WHERE id = ?`

	var row tdengineRow
	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&row.ID, &row.Name, &row.Enable, &row.Host, &row.Port,
		&row.Username, &row.Password, &row.Database,
		&row.SuperTable, &row.TablePrefix, &row.AutoCreateTable, &row.BatchSize,
		&row.FlushInterval, &row.MaxRetries, &row.DevicesConfig,
		&row.CreateTime, &row.UpdateTime,
	)

	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("TDengine配置不存在: %s", id)
	}
	if err != nil {
		return nil, fmt.Errorf("查询TDengine配置失败: %w", err)
	}

	config := row.toModel()
	return &config, nil
}

func (r *northboundTDengineRepository) Create(ctx context.Context, config model.TDengineConfig) error {
	row := modelToTDengineRow(config)

	query := `INSERT INTO northbound_tdengine (
		id, name, enable, host, port, username, password, database,
		super_table, table_prefix, auto_create_table, batch_size, flush_interval, max_retries,
		devices_config, create_time, update_time
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

	_, err := r.db.ExecContext(ctx, query,
		row.ID, row.Name, row.Enable, row.Host, row.Port,
		row.Username, row.Password, row.Database,
		row.SuperTable, row.TablePrefix, row.AutoCreateTable, row.BatchSize,
		row.FlushInterval, row.MaxRetries, row.DevicesConfig,
		row.CreateTime, row.UpdateTime,
	)

	if err != nil {
		return fmt.Errorf("创建TDengine配置失败: %w", err)
	}

	return nil
}

func (r *northboundTDengineRepository) Update(ctx context.Context, config model.TDengineConfig) error {
	row := modelToTDengineRow(config)
	row.UpdateTime = time.Now().Format("2006-01-02 15:04:05")

	query := `UPDATE northbound_tdengine SET 
		name=?, enable=?, host=?, port=?, username=?, password=?, database=?,
		super_table=?, table_prefix=?, auto_create_table=?, batch_size=?, flush_interval=?, max_retries=?,
		devices_config=?, update_time=?
		WHERE id=?`

	result, err := r.db.ExecContext(ctx, query,
		row.Name, row.Enable, row.Host, row.Port, row.Username,
		row.Password, row.Database, row.SuperTable, row.TablePrefix,
		row.AutoCreateTable, row.BatchSize, row.FlushInterval, row.MaxRetries,
		row.DevicesConfig, row.UpdateTime, row.ID,
	)

	if err != nil {
		return fmt.Errorf("更新TDengine配置失败: %w", err)
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		return fmt.Errorf("TDengine配置不存在: %s", config.ID)
	}

	return nil
}

func (r *northboundTDengineRepository) Delete(ctx context.Context, id string) error {
	query := `DELETE FROM northbound_tdengine WHERE id = ?`

	result, err := r.db.ExecContext(ctx, query, id)
	if err != nil {
		return fmt.Errorf("删除TDengine配置失败: %w", err)
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		return fmt.Errorf("TDengine配置不存在: %s", id)
	}

	return nil
}
