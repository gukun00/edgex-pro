package sqlite

import (
	"context"
	"database/sql"
	"edge-gateway/internal/model"
	"encoding/json"
	"fmt"
	"time"
)

// NorthboundHTTPRepository HTTP配置仓储接口
type NorthboundHTTPRepository interface {
	GetAll(ctx context.Context) ([]model.HTTPConfig, error)
	GetByID(ctx context.Context, id string) (*model.HTTPConfig, error)
	Create(ctx context.Context, config model.HTTPConfig) error
	Update(ctx context.Context, config model.HTTPConfig) error
	Delete(ctx context.Context, id string) error
}

type northboundHTTPRepository struct {
	db *sql.DB
}

func NewNorthboundHTTPRepository() (NorthboundHTTPRepository, error) {
	manager, err := GetDBManager()
	if err != nil {
		return nil, err
	}
	return &northboundHTTPRepository{db: manager.GetDB()}, nil
}

// httpRow 数据库行结构
type httpRow struct {
	ID                  string
	Name                string
	Enable              bool
	URL                 string
	Method              sql.NullString
	Headers             sql.NullString
	AuthType            sql.NullString
	Username            sql.NullString
	Password            sql.NullString
	Token               sql.NullString
	APIKeyName          sql.NullString
	APIKeyValue         sql.NullString
	DataEndpoint        sql.NullString
	DeviceEventEndpoint sql.NullString
	CacheEnable         bool
	CacheMaxCount       int
	CacheFlushInterval  string
	DevicesConfig       sql.NullString
	CreateTime          string
	UpdateTime          string
}

// toModel 转换为模型
func (r *httpRow) toModel() model.HTTPConfig {
	config := model.HTTPConfig{
		ID:     r.ID,
		Name:   r.Name,
		Enable: r.Enable,
		URL:    r.URL,
		Cache: model.DataCacheConfig{
			Enable:        r.CacheEnable,
			MaxCount:      r.CacheMaxCount,
			FlushInterval: r.CacheFlushInterval,
		},
		Devices: make(map[string]bool),
	}

	// 解析可选字段
	if r.Method.Valid {
		config.Method = r.Method.String
	} else {
		config.Method = "POST"
	}
	if r.Headers.Valid && r.Headers.String != "" {
		json.Unmarshal([]byte(r.Headers.String), &config.Headers)
	}
	if r.AuthType.Valid {
		config.AuthType = r.AuthType.String
	} else {
		config.AuthType = "None"
	}
	if r.Username.Valid {
		config.Username = r.Username.String
	}
	if r.Password.Valid {
		config.Password = r.Password.String
	}
	if r.Token.Valid {
		config.Token = r.Token.String
	}
	if r.APIKeyName.Valid {
		config.APIKeyName = r.APIKeyName.String
	}
	if r.APIKeyValue.Valid {
		config.APIKeyValue = r.APIKeyValue.String
	}
	if r.DataEndpoint.Valid {
		config.DataEndpoint = r.DataEndpoint.String
	}
	if r.DeviceEventEndpoint.Valid {
		config.DeviceEventEndpoint = r.DeviceEventEndpoint.String
	}

	// 解析设备配置 JSON
	if r.DevicesConfig.Valid && r.DevicesConfig.String != "" {
		json.Unmarshal([]byte(r.DevicesConfig.String), &config.Devices)
	}

	return config
}

// modelToRow 模型转换为数据库行
func modelToHTTPRow(config model.HTTPConfig) *httpRow {
	row := &httpRow{
		ID:                 config.ID,
		Name:               config.Name,
		Enable:             config.Enable,
		URL:                config.URL,
		CacheEnable:        config.Cache.Enable,
		CacheMaxCount:      config.Cache.MaxCount,
		CacheFlushInterval: config.Cache.FlushInterval,
		CreateTime:         time.Now().Format("2006-01-02 15:04:05"),
		UpdateTime:         time.Now().Format("2006-01-02 15:04:05"),
	}

	// 设置可选字段
	if config.Method != "" {
		row.Method = sql.NullString{String: config.Method, Valid: true}
	}
	if len(config.Headers) > 0 {
		headersJSON, _ := json.Marshal(config.Headers)
		row.Headers = sql.NullString{String: string(headersJSON), Valid: true}
	}
	if config.AuthType != "" {
		row.AuthType = sql.NullString{String: config.AuthType, Valid: true}
	}
	if config.Username != "" {
		row.Username = sql.NullString{String: config.Username, Valid: true}
	}
	if config.Password != "" {
		row.Password = sql.NullString{String: config.Password, Valid: true}
	}
	if config.Token != "" {
		row.Token = sql.NullString{String: config.Token, Valid: true}
	}
	if config.APIKeyName != "" {
		row.APIKeyName = sql.NullString{String: config.APIKeyName, Valid: true}
	}
	if config.APIKeyValue != "" {
		row.APIKeyValue = sql.NullString{String: config.APIKeyValue, Valid: true}
	}
	if config.DataEndpoint != "" {
		row.DataEndpoint = sql.NullString{String: config.DataEndpoint, Valid: true}
	}
	if config.DeviceEventEndpoint != "" {
		row.DeviceEventEndpoint = sql.NullString{String: config.DeviceEventEndpoint, Valid: true}
	}

	// 序列化设备配置 JSON
	if len(config.Devices) > 0 {
		devicesJSON, _ := json.Marshal(config.Devices)
		row.DevicesConfig = sql.NullString{String: string(devicesJSON), Valid: true}
	}

	return row
}

func (r *northboundHTTPRepository) GetAll(ctx context.Context) ([]model.HTTPConfig, error) {
	query := `SELECT id, name, enable, url, method, headers, auth_type, username, password,
		token, api_key_name, api_key_value, data_endpoint, device_event_endpoint,
		cache_enable, cache_max_count, cache_flush_interval, devices_config,
		create_time, update_time 
		FROM northbound_http ORDER BY id`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("查询HTTP配置列表失败: %w", err)
	}
	defer rows.Close()

	var configs []model.HTTPConfig
	for rows.Next() {
		var row httpRow
		if err := rows.Scan(
			&row.ID, &row.Name, &row.Enable, &row.URL, &row.Method, &row.Headers,
			&row.AuthType, &row.Username, &row.Password, &row.Token,
			&row.APIKeyName, &row.APIKeyValue, &row.DataEndpoint, &row.DeviceEventEndpoint,
			&row.CacheEnable, &row.CacheMaxCount, &row.CacheFlushInterval,
			&row.DevicesConfig, &row.CreateTime, &row.UpdateTime,
		); err != nil {
			return nil, fmt.Errorf("扫描HTTP配置行失败: %w", err)
		}
		configs = append(configs, row.toModel())
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("遍历HTTP配置列表失败: %w", err)
	}

	return configs, nil
}

func (r *northboundHTTPRepository) GetByID(ctx context.Context, id string) (*model.HTTPConfig, error) {
	query := `SELECT id, name, enable, url, method, headers, auth_type, username, password,
		token, api_key_name, api_key_value, data_endpoint, device_event_endpoint,
		cache_enable, cache_max_count, cache_flush_interval, devices_config,
		create_time, update_time 
		FROM northbound_http WHERE id = ?`

	var row httpRow
	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&row.ID, &row.Name, &row.Enable, &row.URL, &row.Method, &row.Headers,
		&row.AuthType, &row.Username, &row.Password, &row.Token,
		&row.APIKeyName, &row.APIKeyValue, &row.DataEndpoint, &row.DeviceEventEndpoint,
		&row.CacheEnable, &row.CacheMaxCount, &row.CacheFlushInterval,
		&row.DevicesConfig, &row.CreateTime, &row.UpdateTime,
	)

	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("HTTP配置不存在: %s", id)
	}
	if err != nil {
		return nil, fmt.Errorf("查询HTTP配置失败: %w", err)
	}

	config := row.toModel()
	return &config, nil
}

func (r *northboundHTTPRepository) Create(ctx context.Context, config model.HTTPConfig) error {
	row := modelToHTTPRow(config)

	query := `INSERT INTO northbound_http (
		id, name, enable, url, method, headers, auth_type, username, password,
		token, api_key_name, api_key_value, data_endpoint, device_event_endpoint,
		cache_enable, cache_max_count, cache_flush_interval, devices_config,
		create_time, update_time
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

	_, err := r.db.ExecContext(ctx, query,
		row.ID, row.Name, row.Enable, row.URL, row.Method, row.Headers,
		row.AuthType, row.Username, row.Password, row.Token,
		row.APIKeyName, row.APIKeyValue, row.DataEndpoint, row.DeviceEventEndpoint,
		row.CacheEnable, row.CacheMaxCount, row.CacheFlushInterval,
		row.DevicesConfig, row.CreateTime, row.UpdateTime,
	)

	if err != nil {
		return fmt.Errorf("创建HTTP配置失败: %w", err)
	}

	return nil
}

func (r *northboundHTTPRepository) Update(ctx context.Context, config model.HTTPConfig) error {
	row := modelToHTTPRow(config)
	row.UpdateTime = time.Now().Format("2006-01-02 15:04:05")

	query := `UPDATE northbound_http SET 
		name=?, enable=?, url=?, method=?, headers=?, auth_type=?, username=?, password=?,
		token=?, api_key_name=?, api_key_value=?, data_endpoint=?, device_event_endpoint=?,
		cache_enable=?, cache_max_count=?, cache_flush_interval=?, devices_config=?, update_time=?
		WHERE id=?`

	result, err := r.db.ExecContext(ctx, query,
		row.Name, row.Enable, row.URL, row.Method, row.Headers, row.AuthType,
		row.Username, row.Password, row.Token, row.APIKeyName, row.APIKeyValue,
		row.DataEndpoint, row.DeviceEventEndpoint, row.CacheEnable,
		row.CacheMaxCount, row.CacheFlushInterval, row.DevicesConfig,
		row.UpdateTime, row.ID,
	)

	if err != nil {
		return fmt.Errorf("更新HTTP配置失败: %w", err)
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		return fmt.Errorf("HTTP配置不存在: %s", config.ID)
	}

	return nil
}

func (r *northboundHTTPRepository) Delete(ctx context.Context, id string) error {
	query := `DELETE FROM northbound_http WHERE id = ?`

	result, err := r.db.ExecContext(ctx, query, id)
	if err != nil {
		return fmt.Errorf("删除HTTP配置失败: %w", err)
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		return fmt.Errorf("HTTP配置不存在: %s", id)
	}

	return nil
}
