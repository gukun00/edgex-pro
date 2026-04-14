package sqlite

import (
	"context"
	"database/sql"
	"edge-gateway/internal/model"
	"encoding/json"
	"fmt"
	"time"
)

type DeviceRepository interface {
	Create(ctx context.Context, device *model.Device, channelID string) error
	Update(ctx context.Context, device *model.Device, channelID string) error
	Delete(ctx context.Context, id string) error
	GetByID(ctx context.Context, id string) (*model.Device, error)
	GetByChannelID(ctx context.Context, channelID string) ([]*model.Device, error)
	UpdateState(ctx context.Context, id string, state int) error
	UpdateQualityScore(ctx context.Context, id string, score int) error
}

type deviceRepository struct {
	db *sql.DB
}

func NewDeviceRepository() (DeviceRepository, error) {
	manager, err := GetDBManager()
	if err != nil {
		return nil, err
	}
	return &deviceRepository{db: manager.GetDB()}, nil
}

type deviceRow struct {
	ID                string
	ChannelID         string
	Name              string
	Enable            bool
	Interval          int
	DeviceFile        sql.NullString
	Config            sql.NullString
	StorageEnable     bool
	StorageStrategy   sql.NullString
	StorageInterval   sql.NullInt64
	StorageMaxRecords sql.NullInt64
	State             int
	QualityScore      int
	FailCount         int
	SuccessCount      int
	LastFailTime      sql.NullString
	NextRetryTime     sql.NullString
	LastCollectTime   sql.NullString
	CreateTime        string
	UpdateTime        string
}

func (r *deviceRow) toModel() (*model.Device, error) {
	device := &model.Device{
		ID:           r.ID,
		Name:         r.Name,
		Enable:       r.Enable,
		Interval:     model.Duration(time.Duration(r.Interval) * time.Millisecond),
		Points:       []model.Point{},
		State:        r.State,
		QualityScore: r.QualityScore,
		NodeRuntime: &model.NodeRuntime{
			FailCount:    r.FailCount,
			SuccessCount: r.SuccessCount,
			State:        r.State,
		},
	}

	if r.DeviceFile.Valid {
		device.DeviceFile = r.DeviceFile.String
	}

	if r.Config.Valid {
		var config map[string]interface{}
		if err := json.Unmarshal([]byte(r.Config.String), &config); err == nil {
			device.Config = config
		}
	}

	device.Storage = model.DeviceStorage{
		Enable: r.StorageEnable,
	}

	if r.StorageStrategy.Valid {
		device.Storage.Strategy = r.StorageStrategy.String
	}

	if r.StorageInterval.Valid {
		device.Storage.Interval = int(r.StorageInterval.Int64)
	}

	if r.StorageMaxRecords.Valid {
		device.Storage.MaxRecords = int(r.StorageMaxRecords.Int64)
	}

	if r.LastFailTime.Valid && r.LastFailTime.String != "" {
		if t, err := time.Parse("2006-01-02 15:04:05", r.LastFailTime.String); err == nil {
			device.NodeRuntime.LastFailTime = t
		}
	}

	if r.NextRetryTime.Valid && r.NextRetryTime.String != "" {
		if t, err := time.Parse("2006-01-02 15:04:05", r.NextRetryTime.String); err == nil {
			device.NodeRuntime.NextRetryTime = t
		}
	}

	if r.LastCollectTime.Valid && r.LastCollectTime.String != "" {
		if t, err := time.Parse("2006-01-02 15:04:05", r.LastCollectTime.String); err == nil {
			device.NodeRuntime.LastFailTime = t
		}
	}

	return device, nil
}

func modelToDeviceRow(device *model.Device, channelID string) (*deviceRow, error) {
	configJSON := ""
	if device.Config != nil {
		data, err := json.Marshal(device.Config)
		if err != nil {
			return nil, err
		}
		configJSON = string(data)
	}

	row := &deviceRow{
		ID:                device.ID,
		ChannelID:         channelID,
		Name:              device.Name,
		Enable:            device.Enable,
		Interval:          int(time.Duration(device.Interval).Milliseconds()),
		DeviceFile:        sql.NullString{String: device.DeviceFile, Valid: device.DeviceFile != ""},
		Config:            sql.NullString{String: configJSON, Valid: configJSON != ""},
		StorageEnable:     device.Storage.Enable,
		StorageStrategy:   sql.NullString{String: device.Storage.Strategy, Valid: device.Storage.Strategy != ""},
		StorageInterval:   sql.NullInt64{Int64: int64(device.Storage.Interval), Valid: device.Storage.Interval > 0},
		StorageMaxRecords: sql.NullInt64{Int64: int64(device.Storage.MaxRecords), Valid: device.Storage.MaxRecords > 0},
		State:             device.State,
		QualityScore:      device.QualityScore,
		UpdateTime:        time.Now().Format("2006-01-02 15:04:05"),
	}

	if device.NodeRuntime != nil {
		row.FailCount = device.NodeRuntime.FailCount
		row.SuccessCount = device.NodeRuntime.SuccessCount

		if !device.NodeRuntime.LastFailTime.IsZero() {
			row.LastFailTime = sql.NullString{
				String: device.NodeRuntime.LastFailTime.Format("2006-01-02 15:04:05"),
				Valid:  true,
			}
		}

		if !device.NodeRuntime.NextRetryTime.IsZero() {
			row.NextRetryTime = sql.NullString{
				String: device.NodeRuntime.NextRetryTime.Format("2006-01-02 15:04:05"),
				Valid:  true,
			}
		}
	}

	return row, nil
}

func (r *deviceRepository) Create(ctx context.Context, device *model.Device, channelID string) error {
	row, err := modelToDeviceRow(device, channelID)
	if err != nil {
		return err
	}

	query := `INSERT INTO devices (id, channel_id, name, enable, interval, device_file, config, storage_enable, storage_strategy, storage_interval, storage_max_records, state, quality_score, fail_count, success_count, last_fail_time, next_retry_time, last_collect_time, create_time, update_time) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

	_, err = r.db.ExecContext(ctx, query,
		row.ID, row.ChannelID, row.Name, row.Enable, row.Interval,
		row.DeviceFile, row.Config, row.StorageEnable, row.StorageStrategy,
		row.StorageInterval, row.StorageMaxRecords, row.State, row.QualityScore,
		row.FailCount, row.SuccessCount, row.LastFailTime, row.NextRetryTime,
		row.LastCollectTime, time.Now().Format("2006-01-02 15:04:05"), row.UpdateTime,
	)

	if err != nil {
		return fmt.Errorf("创建设备失败: %w", err)
	}

	return nil
}

func (r *deviceRepository) Update(ctx context.Context, device *model.Device, channelID string) error {
	row, err := modelToDeviceRow(device, channelID)
	if err != nil {
		return err
	}

	query := `UPDATE devices SET name=?, enable=?, interval=?, device_file=?, config=?, storage_enable=?, storage_strategy=?, storage_interval=?, storage_max_records=?, state=?, quality_score=?, fail_count=?, success_count=?, last_fail_time=?, next_retry_time=?, last_collect_time=?, update_time=? WHERE id=? AND channel_id=?`

	result, err := r.db.ExecContext(ctx, query,
		row.Name, row.Enable, row.Interval, row.DeviceFile, row.Config,
		row.StorageEnable, row.StorageStrategy, row.StorageInterval, row.StorageMaxRecords,
		row.State, row.QualityScore, row.FailCount, row.SuccessCount,
		row.LastFailTime, row.NextRetryTime, row.LastCollectTime, row.UpdateTime,
		row.ID, row.ChannelID,
	)

	if err != nil {
		return fmt.Errorf("更新设备失败: %w", err)
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		return fmt.Errorf("设备不存在: %s", device.ID)
	}

	return nil
}

func (r *deviceRepository) Delete(ctx context.Context, id string) error {
	query := `DELETE FROM devices WHERE id=?`
	result, err := r.db.ExecContext(ctx, query, id)
	if err != nil {
		return fmt.Errorf("删除设备失败: %w", err)
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		return fmt.Errorf("设备不存在: %s", id)
	}

	return nil
}

func (r *deviceRepository) GetByID(ctx context.Context, id string) (*model.Device, error) {
	query := `SELECT id, channel_id, name, enable, interval, device_file, config, storage_enable, storage_strategy, storage_interval, storage_max_records, state, quality_score, fail_count, success_count, last_fail_time, next_retry_time, last_collect_time, create_time, update_time FROM devices WHERE id=?`

	var row deviceRow
	// 增加超时上下文，设置合理时长（如500ms-1s），避免无限等待
	ctx, cancel := context.WithTimeout(ctx, 2000*time.Millisecond)
	defer cancel() // 确保函数退出时释放资源
	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&row.ID, &row.ChannelID, &row.Name, &row.Enable, &row.Interval,
		&row.DeviceFile, &row.Config, &row.StorageEnable, &row.StorageStrategy,
		&row.StorageInterval, &row.StorageMaxRecords, &row.State, &row.QualityScore,
		&row.FailCount, &row.SuccessCount, &row.LastFailTime, &row.NextRetryTime,
		&row.LastCollectTime, &row.CreateTime, &row.UpdateTime,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("设备不存在: %s", id)
		}
		return nil, fmt.Errorf("查询设备失败: %w", err)
	}

	return row.toModel()
}

func (r *deviceRepository) GetByChannelID(ctx context.Context, channelID string) ([]*model.Device, error) {
	query := `SELECT id, channel_id, name, enable, interval, device_file, config, storage_enable, storage_strategy, storage_interval, storage_max_records, state, quality_score, fail_count, success_count, last_fail_time, next_retry_time, last_collect_time, create_time, update_time FROM devices WHERE channel_id=? ORDER BY create_time DESC`

	ctx, cancel := context.WithTimeout(ctx, 2000*time.Millisecond)
	defer cancel() // 确保函数退出时释放资源
	rows, err := r.db.QueryContext(ctx, query, channelID)
	if err != nil {
		return nil, fmt.Errorf("查询设备列表失败: %w", err)
	}
	defer rows.Close()

	var devices []*model.Device
	for rows.Next() {
		var row deviceRow
		if err := rows.Scan(
			&row.ID, &row.ChannelID, &row.Name, &row.Enable, &row.Interval,
			&row.DeviceFile, &row.Config, &row.StorageEnable, &row.StorageStrategy,
			&row.StorageInterval, &row.StorageMaxRecords, &row.State, &row.QualityScore,
			&row.FailCount, &row.SuccessCount, &row.LastFailTime, &row.NextRetryTime,
			&row.LastCollectTime, &row.CreateTime, &row.UpdateTime,
		); err != nil {
			return nil, fmt.Errorf("扫描设备行失败: %w", err)
		}

		device, err := row.toModel()
		if err != nil {
			return nil, err
		}

		devices = append(devices, device)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("遍历设备列表失败: %w", err)
	}

	return devices, nil
}

func (r *deviceRepository) UpdateState(ctx context.Context, id string, state int) error {
	query := `UPDATE devices SET state=?, update_time=? WHERE id=?`
	now := time.Now().Format("2006-01-02 15:04:05")

	result, err := r.db.ExecContext(ctx, query, state, now, id)
	if err != nil {
		return fmt.Errorf("更新设备状态失败: %w", err)
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		return fmt.Errorf("设备不存在: %s", id)
	}

	return nil
}

func (r *deviceRepository) UpdateQualityScore(ctx context.Context, id string, score int) error {
	query := `UPDATE devices SET quality_score=?, update_time=? WHERE id=?`
	now := time.Now().Format("2006-01-02 15:04:05")

	result, err := r.db.ExecContext(ctx, query, score, now, id)
	if err != nil {
		return fmt.Errorf("更新设备质量评分失败: %w", err)
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		return fmt.Errorf("设备不存在: %s", id)
	}

	return nil
}
