package sqlite

import (
	"context"
	"database/sql"
	"edge-gateway/internal/model"
	"encoding/json"
	"fmt"
	"time"
)

// NorthboundSparkplugBRepository Sparkplug B配置仓储接口
type NorthboundSparkplugBRepository interface {
	GetAll(ctx context.Context) ([]model.SparkplugBConfig, error)
	GetByID(ctx context.Context, id string) (*model.SparkplugBConfig, error)
	Create(ctx context.Context, config model.SparkplugBConfig) error
	Update(ctx context.Context, config model.SparkplugBConfig) error
	Delete(ctx context.Context, id string) error
}

type northboundSparkplugBRepository struct {
	db *sql.DB
}

func NewNorthboundSparkplugBRepository() (NorthboundSparkplugBRepository, error) {
	manager, err := GetDBManager()
	if err != nil {
		return nil, err
	}
	return &northboundSparkplugBRepository{db: manager.GetDB()}, nil
}

// sparkplugBRow 数据库行结构
type sparkplugBRow struct {
	ID             string
	Name           string
	Enable         bool
	ClientID       string
	GroupID        string
	NodeID         string
	EnableAlias    bool
	GroupPath      bool
	OfflineCache   bool
	CacheMemSize   int
	CacheDiskSize  int
	CacheResendInt int
	Broker         string
	Port           int
	Username       sql.NullString
	Password       sql.NullString
	SSL            bool
	CACert         sql.NullString
	ClientCert     sql.NullString
	ClientKey      sql.NullString
	KeyPassword    sql.NullString
	DevicesConfig  sql.NullString
	CreateTime     string
	UpdateTime     string
}

// toModel 转换为模型
func (r *sparkplugBRow) toModel() model.SparkplugBConfig {
	config := model.SparkplugBConfig{
		ID:             r.ID,
		Name:           r.Name,
		Enable:         r.Enable,
		ClientID:       r.ClientID,
		GroupID:        r.GroupID,
		NodeID:         r.NodeID,
		EnableAlias:    r.EnableAlias,
		GroupPath:      r.GroupPath,
		OfflineCache:   r.OfflineCache,
		CacheMemSize:   r.CacheMemSize,
		CacheDiskSize:  r.CacheDiskSize,
		CacheResendInt: r.CacheResendInt,
		Broker:         r.Broker,
		Port:           r.Port,
		SSL:            r.SSL,
		Devices:        make(map[string]bool),
	}

	// 解析可选字段
	if r.Username.Valid {
		config.Username = r.Username.String
	}
	if r.Password.Valid {
		config.Password = r.Password.String
	}
	if r.CACert.Valid {
		config.CACert = r.CACert.String
	}
	if r.ClientCert.Valid {
		config.ClientCert = r.ClientCert.String
	}
	if r.ClientKey.Valid {
		config.ClientKey = r.ClientKey.String
	}
	if r.KeyPassword.Valid {
		config.KeyPassword = r.KeyPassword.String
	}

	// 解析设备配置 JSON
	if r.DevicesConfig.Valid && r.DevicesConfig.String != "" {
		json.Unmarshal([]byte(r.DevicesConfig.String), &config.Devices)
	}

	return config
}

// modelToRow 模型转换为数据库行
func modelToSparkplugBRow(config model.SparkplugBConfig) *sparkplugBRow {
	row := &sparkplugBRow{
		ID:             config.ID,
		Name:           config.Name,
		Enable:         config.Enable,
		ClientID:       config.ClientID,
		GroupID:        config.GroupID,
		NodeID:         config.NodeID,
		EnableAlias:    config.EnableAlias,
		GroupPath:      config.GroupPath,
		OfflineCache:   config.OfflineCache,
		CacheMemSize:   config.CacheMemSize,
		CacheDiskSize:  config.CacheDiskSize,
		CacheResendInt: config.CacheResendInt,
		Broker:         config.Broker,
		Port:           config.Port,
		SSL:            config.SSL,
		CreateTime:     time.Now().Format("2006-01-02 15:04:05"),
		UpdateTime:     time.Now().Format("2006-01-02 15:04:05"),
	}

	// 设置可选字段
	if config.Username != "" {
		row.Username = sql.NullString{String: config.Username, Valid: true}
	}
	if config.Password != "" {
		row.Password = sql.NullString{String: config.Password, Valid: true}
	}
	if config.CACert != "" {
		row.CACert = sql.NullString{String: config.CACert, Valid: true}
	}
	if config.ClientCert != "" {
		row.ClientCert = sql.NullString{String: config.ClientCert, Valid: true}
	}
	if config.ClientKey != "" {
		row.ClientKey = sql.NullString{String: config.ClientKey, Valid: true}
	}
	if config.KeyPassword != "" {
		row.KeyPassword = sql.NullString{String: config.KeyPassword, Valid: true}
	}

	// 序列化设备配置 JSON
	if len(config.Devices) > 0 {
		devicesJSON, _ := json.Marshal(config.Devices)
		row.DevicesConfig = sql.NullString{String: string(devicesJSON), Valid: true}
	}

	return row
}

func (r *northboundSparkplugBRepository) GetAll(ctx context.Context) ([]model.SparkplugBConfig, error) {
	query := `SELECT id, name, enable, client_id, group_id, node_id, enable_alias,
		group_path, offline_cache, cache_mem_size, cache_disk_size, cache_resend_int,
		broker, port, username, password, ssl, ca_cert, client_cert, client_key,
		key_password, devices_config, create_time, update_time 
		FROM northbound_sparkplug_b ORDER BY id`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("查询Sparkplug B配置列表失败: %w", err)
	}
	defer rows.Close()

	var configs []model.SparkplugBConfig
	for rows.Next() {
		var row sparkplugBRow
		if err := rows.Scan(
			&row.ID, &row.Name, &row.Enable, &row.ClientID, &row.GroupID, &row.NodeID,
			&row.EnableAlias, &row.GroupPath, &row.OfflineCache, &row.CacheMemSize,
			&row.CacheDiskSize, &row.CacheResendInt, &row.Broker, &row.Port,
			&row.Username, &row.Password, &row.SSL, &row.CACert, &row.ClientCert,
			&row.ClientKey, &row.KeyPassword, &row.DevicesConfig,
			&row.CreateTime, &row.UpdateTime,
		); err != nil {
			return nil, fmt.Errorf("扫描Sparkplug B配置行失败: %w", err)
		}
		configs = append(configs, row.toModel())
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("遍历Sparkplug B配置列表失败: %w", err)
	}

	return configs, nil
}

func (r *northboundSparkplugBRepository) GetByID(ctx context.Context, id string) (*model.SparkplugBConfig, error) {
	query := `SELECT id, name, enable, client_id, group_id, node_id, enable_alias,
		group_path, offline_cache, cache_mem_size, cache_disk_size, cache_resend_int,
		broker, port, username, password, ssl, ca_cert, client_cert, client_key,
		key_password, devices_config, create_time, update_time 
		FROM northbound_sparkplug_b WHERE id = ?`

	var row sparkplugBRow
	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&row.ID, &row.Name, &row.Enable, &row.ClientID, &row.GroupID, &row.NodeID,
		&row.EnableAlias, &row.GroupPath, &row.OfflineCache, &row.CacheMemSize,
		&row.CacheDiskSize, &row.CacheResendInt, &row.Broker, &row.Port,
		&row.Username, &row.Password, &row.SSL, &row.CACert, &row.ClientCert,
		&row.ClientKey, &row.KeyPassword, &row.DevicesConfig,
		&row.CreateTime, &row.UpdateTime,
	)

	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("Sparkplug B配置不存在: %s", id)
	}
	if err != nil {
		return nil, fmt.Errorf("查询Sparkplug B配置失败: %w", err)
	}

	config := row.toModel()
	return &config, nil
}

func (r *northboundSparkplugBRepository) Create(ctx context.Context, config model.SparkplugBConfig) error {
	row := modelToSparkplugBRow(config)

	query := `INSERT INTO northbound_sparkplug_b (
		id, name, enable, client_id, group_id, node_id, enable_alias,
		group_path, offline_cache, cache_mem_size, cache_disk_size, cache_resend_int,
		broker, port, username, password, ssl, ca_cert, client_cert, client_key,
		key_password, devices_config, create_time, update_time
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

	_, err := r.db.ExecContext(ctx, query,
		row.ID, row.Name, row.Enable, row.ClientID, row.GroupID, row.NodeID,
		row.EnableAlias, row.GroupPath, row.OfflineCache, row.CacheMemSize,
		row.CacheDiskSize, row.CacheResendInt, row.Broker, row.Port,
		row.Username, row.Password, row.SSL, row.CACert, row.ClientCert,
		row.ClientKey, row.KeyPassword, row.DevicesConfig,
		row.CreateTime, row.UpdateTime,
	)

	if err != nil {
		return fmt.Errorf("创建Sparkplug B配置失败: %w", err)
	}

	return nil
}

func (r *northboundSparkplugBRepository) Update(ctx context.Context, config model.SparkplugBConfig) error {
	row := modelToSparkplugBRow(config)
	row.UpdateTime = time.Now().Format("2006-01-02 15:04:05")

	query := `UPDATE northbound_sparkplug_b SET 
		name=?, enable=?, client_id=?, group_id=?, node_id=?, enable_alias=?,
		group_path=?, offline_cache=?, cache_mem_size=?, cache_disk_size=?, cache_resend_int=?,
		broker=?, port=?, username=?, password=?, ssl=?, ca_cert=?, client_cert=?, client_key=?,
		key_password=?, devices_config=?, update_time=?
		WHERE id=?`

	result, err := r.db.ExecContext(ctx, query,
		row.Name, row.Enable, row.ClientID, row.GroupID, row.NodeID,
		row.EnableAlias, row.GroupPath, row.OfflineCache, row.CacheMemSize,
		row.CacheDiskSize, row.CacheResendInt, row.Broker, row.Port,
		row.Username, row.Password, row.SSL, row.CACert, row.ClientCert,
		row.ClientKey, row.KeyPassword, row.DevicesConfig,
		row.UpdateTime, row.ID,
	)

	if err != nil {
		return fmt.Errorf("更新Sparkplug B配置失败: %w", err)
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		return fmt.Errorf("Sparkplug B配置不存在: %s", config.ID)
	}

	return nil
}

func (r *northboundSparkplugBRepository) Delete(ctx context.Context, id string) error {
	query := `DELETE FROM northbound_sparkplug_b WHERE id = ?`

	result, err := r.db.ExecContext(ctx, query, id)
	if err != nil {
		return fmt.Errorf("删除Sparkplug B配置失败: %w", err)
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		return fmt.Errorf("Sparkplug B配置不存在: %s", id)
	}

	return nil
}
