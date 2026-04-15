package sqlite

import (
	"context"
	"database/sql"
	"edge-gateway/internal/model"
	"encoding/json"
	"fmt"
	"time"
)

// NorthboundMQTTRepository MQTT配置仓储接口
type NorthboundMQTTRepository interface {
	GetAll(ctx context.Context) ([]model.MQTTConfig, error)
	GetByID(ctx context.Context, id string) (*model.MQTTConfig, error)
	Create(ctx context.Context, config model.MQTTConfig) error
	Update(ctx context.Context, config model.MQTTConfig) error
	Delete(ctx context.Context, id string) error
}

type northboundMQTTRepository struct {
	db *sql.DB
}

func NewNorthboundMQTTRepository() (NorthboundMQTTRepository, error) {
	manager, err := GetDBManager()
	if err != nil {
		return nil, err
	}
	return &northboundMQTTRepository{db: manager.GetDB()}, nil
}

// mqttRow 数据库行结构
type mqttRow struct {
	ID                   string
	Name                 string
	Enable               bool
	Broker               string
	ClientID             string
	Topic                string
	SubscribeTopic       sql.NullString
	StatusTopic          sql.NullString
	LwtTopic             sql.NullString
	DeviceStatusTopic    sql.NullString
	DeviceLifecycleTopic sql.NullString
	OnlinePayload        sql.NullString
	OfflinePayload       sql.NullString
	LwtPayload           sql.NullString
	IgnoreOfflineData    bool
	WriteResponseTopic   sql.NullString
	Username             sql.NullString
	Password             sql.NullString
	CacheEnable          bool
	CacheMaxCount        int
	CacheFlushInterval   string
	DevicesConfig        sql.NullString
	CreateTime           string
	UpdateTime           string
}

// toModel 转换为模型
func (r *mqttRow) toModel() model.MQTTConfig {
	config := model.MQTTConfig{
		ID:                r.ID,
		Name:              r.Name,
		Enable:            r.Enable,
		Broker:            r.Broker,
		ClientID:          r.ClientID,
		Topic:             r.Topic,
		IgnoreOfflineData: r.IgnoreOfflineData,
		Cache: model.DataCacheConfig{
			Enable:        r.CacheEnable,
			MaxCount:      r.CacheMaxCount,
			FlushInterval: r.CacheFlushInterval,
		},
		Devices: make(map[string]model.DevicePublishConfig),
	}

	// 解析可选字段
	if r.SubscribeTopic.Valid {
		config.SubscribeTopic = r.SubscribeTopic.String
	}
	if r.StatusTopic.Valid {
		config.StatusTopic = r.StatusTopic.String
	}
	if r.LwtTopic.Valid {
		config.LwtTopic = r.LwtTopic.String
	}
	if r.DeviceStatusTopic.Valid {
		config.DeviceStatusTopic = r.DeviceStatusTopic.String
	}
	if r.DeviceLifecycleTopic.Valid {
		config.DeviceLifecycleTopic = r.DeviceLifecycleTopic.String
	}
	if r.OnlinePayload.Valid {
		config.OnlinePayload = r.OnlinePayload.String
	}
	if r.OfflinePayload.Valid {
		config.OfflinePayload = r.OfflinePayload.String
	}
	if r.LwtPayload.Valid {
		config.LwtPayload = r.LwtPayload.String
	}
	if r.WriteResponseTopic.Valid {
		config.WriteResponseTopic = r.WriteResponseTopic.String
	}
	if r.Username.Valid {
		config.Username = r.Username.String
	}
	if r.Password.Valid {
		config.Password = r.Password.String
	}

	// 解析设备配置 JSON
	if r.DevicesConfig.Valid && r.DevicesConfig.String != "" {
		json.Unmarshal([]byte(r.DevicesConfig.String), &config.Devices)
	}

	return config
}

// modelToRow 模型转换为数据库行
func modelToMQTTRow(config model.MQTTConfig) *mqttRow {
	row := &mqttRow{
		ID:                 config.ID,
		Name:               config.Name,
		Enable:             config.Enable,
		Broker:             config.Broker,
		ClientID:           config.ClientID,
		Topic:              config.Topic,
		IgnoreOfflineData:  config.IgnoreOfflineData,
		CacheEnable:        config.Cache.Enable,
		CacheMaxCount:      config.Cache.MaxCount,
		CacheFlushInterval: config.Cache.FlushInterval,
		CreateTime:         time.Now().Format("2006-01-02 15:04:05"),
		UpdateTime:         time.Now().Format("2006-01-02 15:04:05"),
	}

	// 设置可选字段
	if config.SubscribeTopic != "" {
		row.SubscribeTopic = sql.NullString{String: config.SubscribeTopic, Valid: true}
	}
	if config.StatusTopic != "" {
		row.StatusTopic = sql.NullString{String: config.StatusTopic, Valid: true}
	}
	if config.LwtTopic != "" {
		row.LwtTopic = sql.NullString{String: config.LwtTopic, Valid: true}
	}
	if config.DeviceStatusTopic != "" {
		row.DeviceStatusTopic = sql.NullString{String: config.DeviceStatusTopic, Valid: true}
	}
	if config.DeviceLifecycleTopic != "" {
		row.DeviceLifecycleTopic = sql.NullString{String: config.DeviceLifecycleTopic, Valid: true}
	}
	if config.OnlinePayload != "" {
		row.OnlinePayload = sql.NullString{String: config.OnlinePayload, Valid: true}
	}
	if config.OfflinePayload != "" {
		row.OfflinePayload = sql.NullString{String: config.OfflinePayload, Valid: true}
	}
	if config.LwtPayload != "" {
		row.LwtPayload = sql.NullString{String: config.LwtPayload, Valid: true}
	}
	if config.WriteResponseTopic != "" {
		row.WriteResponseTopic = sql.NullString{String: config.WriteResponseTopic, Valid: true}
	}
	if config.Username != "" {
		row.Username = sql.NullString{String: config.Username, Valid: true}
	}
	if config.Password != "" {
		row.Password = sql.NullString{String: config.Password, Valid: true}
	}

	// 序列化设备配置 JSON
	if len(config.Devices) > 0 {
		devicesJSON, _ := json.Marshal(config.Devices)
		row.DevicesConfig = sql.NullString{String: string(devicesJSON), Valid: true}
	}

	return row
}

func (r *northboundMQTTRepository) GetAll(ctx context.Context) ([]model.MQTTConfig, error) {
	query := `SELECT id, name, enable, broker, client_id, topic, subscribe_topic, 
		status_topic, lwt_topic, device_status_topic, device_lifecycle_topic,
		online_payload, offline_payload, lwt_payload, ignore_offline_data,
		write_response_topic, username, password, cache_enable, cache_max_count, 
		cache_flush_interval, devices_config, create_time, update_time 
		FROM northbound_mqtt ORDER BY id`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("查询MQTT配置列表失败: %w", err)
	}
	defer rows.Close()

	var configs []model.MQTTConfig
	for rows.Next() {
		var row mqttRow
		if err := rows.Scan(
			&row.ID, &row.Name, &row.Enable, &row.Broker, &row.ClientID, &row.Topic,
			&row.SubscribeTopic, &row.StatusTopic, &row.LwtTopic,
			&row.DeviceStatusTopic, &row.DeviceLifecycleTopic,
			&row.OnlinePayload, &row.OfflinePayload, &row.LwtPayload,
			&row.IgnoreOfflineData, &row.WriteResponseTopic,
			&row.Username, &row.Password, &row.CacheEnable,
			&row.CacheMaxCount, &row.CacheFlushInterval, &row.DevicesConfig,
			&row.CreateTime, &row.UpdateTime,
		); err != nil {
			return nil, fmt.Errorf("扫描MQTT配置行失败: %w", err)
		}
		configs = append(configs, row.toModel())
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("遍历MQTT配置列表失败: %w", err)
	}

	return configs, nil
}

func (r *northboundMQTTRepository) GetByID(ctx context.Context, id string) (*model.MQTTConfig, error) {
	query := `SELECT id, name, enable, broker, client_id, topic, subscribe_topic, 
		status_topic, lwt_topic, device_status_topic, device_lifecycle_topic,
		online_payload, offline_payload, lwt_payload, ignore_offline_data,
		write_response_topic, username, password, cache_enable, cache_max_count, 
		cache_flush_interval, devices_config, create_time, update_time 
		FROM northbound_mqtt WHERE id = ?`

	var row mqttRow
	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&row.ID, &row.Name, &row.Enable, &row.Broker, &row.ClientID, &row.Topic,
		&row.SubscribeTopic, &row.StatusTopic, &row.LwtTopic,
		&row.DeviceStatusTopic, &row.DeviceLifecycleTopic,
		&row.OnlinePayload, &row.OfflinePayload, &row.LwtPayload,
		&row.IgnoreOfflineData, &row.WriteResponseTopic,
		&row.Username, &row.Password, &row.CacheEnable,
		&row.CacheMaxCount, &row.CacheFlushInterval, &row.DevicesConfig,
		&row.CreateTime, &row.UpdateTime,
	)

	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("MQTT配置不存在: %s", id)
	}
	if err != nil {
		return nil, fmt.Errorf("查询MQTT配置失败: %w", err)
	}

	config := row.toModel()
	return &config, nil
}

func (r *northboundMQTTRepository) Create(ctx context.Context, config model.MQTTConfig) error {
	row := modelToMQTTRow(config)

	query := `INSERT INTO northbound_mqtt (
		id, name, enable, broker, client_id, topic, subscribe_topic,
		status_topic, lwt_topic, device_status_topic, device_lifecycle_topic,
		online_payload, offline_payload, lwt_payload, ignore_offline_data,
		write_response_topic, username, password, cache_enable, cache_max_count,
		cache_flush_interval, devices_config, create_time, update_time
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

	_, err := r.db.ExecContext(ctx, query,
		row.ID, row.Name, row.Enable, row.Broker, row.ClientID, row.Topic,
		row.SubscribeTopic, row.StatusTopic, row.LwtTopic,
		row.DeviceStatusTopic, row.DeviceLifecycleTopic,
		row.OnlinePayload, row.OfflinePayload, row.LwtPayload,
		row.IgnoreOfflineData, row.WriteResponseTopic,
		row.Username, row.Password, row.CacheEnable,
		row.CacheMaxCount, row.CacheFlushInterval, row.DevicesConfig,
		row.CreateTime, row.UpdateTime,
	)

	if err != nil {
		return fmt.Errorf("创建MQTT配置失败: %w", err)
	}

	return nil
}

func (r *northboundMQTTRepository) Update(ctx context.Context, config model.MQTTConfig) error {
	row := modelToMQTTRow(config)
	row.UpdateTime = time.Now().Format("2006-01-02 15:04:05")

	query := `UPDATE northbound_mqtt SET 
		name=?, enable=?, broker=?, client_id=?, topic=?, subscribe_topic=?,
		status_topic=?, lwt_topic=?, device_status_topic=?, device_lifecycle_topic=?,
		online_payload=?, offline_payload=?, lwt_payload=?, ignore_offline_data=?,
		write_response_topic=?, username=?, password=?, cache_enable=?, cache_max_count=?,
		cache_flush_interval=?, devices_config=?, update_time=?
		WHERE id=?`

	result, err := r.db.ExecContext(ctx, query,
		row.Name, row.Enable, row.Broker, row.ClientID, row.Topic,
		row.SubscribeTopic, row.StatusTopic, row.LwtTopic,
		row.DeviceStatusTopic, row.DeviceLifecycleTopic,
		row.OnlinePayload, row.OfflinePayload, row.LwtPayload,
		row.IgnoreOfflineData, row.WriteResponseTopic,
		row.Username, row.Password, row.CacheEnable,
		row.CacheMaxCount, row.CacheFlushInterval, row.DevicesConfig,
		row.UpdateTime, row.ID,
	)

	if err != nil {
		return fmt.Errorf("更新MQTT配置失败: %w", err)
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		return fmt.Errorf("MQTT配置不存在: %s", config.ID)
	}

	return nil
}

func (r *northboundMQTTRepository) Delete(ctx context.Context, id string) error {
	query := `DELETE FROM northbound_mqtt WHERE id = ?`

	result, err := r.db.ExecContext(ctx, query, id)
	if err != nil {
		return fmt.Errorf("删除MQTT配置失败: %w", err)
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		return fmt.Errorf("MQTT配置不存在: %s", id)
	}

	return nil
}
