package sqlite

import (
	"context"
	"database/sql"
	"edge-gateway/internal/model"
	"encoding/json"
	"fmt"
	"time"
)

type ChannelRepository interface {
	Create(ctx context.Context, channel *model.Channel) error
	Update(ctx context.Context, channel *model.Channel) error
	Delete(ctx context.Context, id string) error
	GetByID(ctx context.Context, id string) (*model.Channel, error)
	GetAll(ctx context.Context) ([]*model.Channel, error)
	UpdateState(ctx context.Context, id string, state int) error
	UpdateRuntime(ctx context.Context, id string, failCount, successCount int, lastFailTime time.Time) error
}

type channelRepository struct {
	db *sql.DB
}

func NewChannelRepository() (ChannelRepository, error) {
	manager, err := GetDBManager()
	if err != nil {
		return nil, err
	}
	return &channelRepository{db: manager.GetDB()}, nil
}

type channelRow struct {
	ID            string
	Name          string
	Protocol      string
	Enable        bool
	Config        sql.NullString
	FailCount     int
	SuccessCount  int
	LastFailTime  sql.NullString
	NextRetryTime sql.NullString
	State         int
	CreateTime    string
	UpdateTime    string
}

func (r *channelRow) toModel() (*model.Channel, error) {
	channel := &model.Channel{
		ID:       r.ID,
		Name:     r.Name,
		Protocol: r.Protocol,
		Enable:   r.Enable,
		Devices:  []model.Device{},
		NodeRuntime: &model.NodeRuntime{
			FailCount:    r.FailCount,
			SuccessCount: r.SuccessCount,
			State:        r.State,
		},
	}

	if r.Config.Valid {
		var config map[string]interface{}
		if err := json.Unmarshal([]byte(r.Config.String), &config); err == nil {
			channel.Config = config
		}
	}

	if r.LastFailTime.Valid && r.LastFailTime.String != "" {
		if t, err := time.Parse("2006-01-02 15:04:05", r.LastFailTime.String); err == nil {
			channel.NodeRuntime.LastFailTime = t
		}
	}

	if r.NextRetryTime.Valid && r.NextRetryTime.String != "" {
		if t, err := time.Parse("2006-01-02 15:04:05", r.NextRetryTime.String); err == nil {
			channel.NodeRuntime.NextRetryTime = t
		}
	}

	return channel, nil
}

func modelToRow(channel *model.Channel) (*channelRow, error) {
	configJSON := ""
	if channel.Config != nil {
		data, err := json.Marshal(channel.Config)
		if err != nil {
			return nil, err
		}
		configJSON = string(data)
	}

	row := &channelRow{
		ID:           channel.ID,
		Name:         channel.Name,
		Protocol:     channel.Protocol,
		Enable:       channel.Enable,
		Config:       sql.NullString{String: configJSON, Valid: configJSON != ""},
		FailCount:    0,
		SuccessCount: 0,
		State:        0,
		UpdateTime:   time.Now().Format("2006-01-02 15:04:05"),
	}

	if channel.NodeRuntime != nil {
		row.FailCount = channel.NodeRuntime.FailCount
		row.SuccessCount = channel.NodeRuntime.SuccessCount
		row.State = channel.NodeRuntime.State

		if !channel.NodeRuntime.LastFailTime.IsZero() {
			row.LastFailTime = sql.NullString{
				String: channel.NodeRuntime.LastFailTime.Format("2006-01-02 15:04:05"),
				Valid:  true,
			}
		}

		if !channel.NodeRuntime.NextRetryTime.IsZero() {
			row.NextRetryTime = sql.NullString{
				String: channel.NodeRuntime.NextRetryTime.Format("2006-01-02 15:04:05"),
				Valid:  true,
			}
		}
	}

	return row, nil
}

func (r *channelRepository) Create(ctx context.Context, channel *model.Channel) error {
	row, err := modelToRow(channel)
	if err != nil {
		return err
	}

	query := `INSERT INTO channels (id, name, protocol, enable, config, fail_count, success_count, last_fail_time, next_retry_time, state, create_time, update_time) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

	_, err = r.db.ExecContext(ctx, query,
		row.ID, row.Name, row.Protocol, row.Enable, row.Config,
		row.FailCount, row.SuccessCount, row.LastFailTime, row.NextRetryTime,
		row.State, time.Now().Format("2006-01-02 15:04:05"), row.UpdateTime,
	)

	if err != nil {
		return fmt.Errorf("创建通道失败: %w", err)
	}

	return nil
}

func (r *channelRepository) Update(ctx context.Context, channel *model.Channel) error {
	row, err := modelToRow(channel)
	if err != nil {
		return err
	}

	query := `UPDATE channels SET name=?, protocol=?, enable=?, config=?, fail_count=?, success_count=?, last_fail_time=?, next_retry_time=?, state=?, update_time=? WHERE id=?`

	result, err := r.db.ExecContext(ctx, query,
		row.Name, row.Protocol, row.Enable, row.Config,
		row.FailCount, row.SuccessCount, row.LastFailTime, row.NextRetryTime,
		row.State, row.UpdateTime, row.ID,
	)

	if err != nil {
		return fmt.Errorf("更新通道失败: %w", err)
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		return fmt.Errorf("通道不存在: %s", channel.ID)
	}

	return nil
}

func (r *channelRepository) Delete(ctx context.Context, id string) error {
	query := `DELETE FROM channels WHERE id=?`
	result, err := r.db.ExecContext(ctx, query, id)
	if err != nil {
		return fmt.Errorf("删除通道失败: %w", err)
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		return fmt.Errorf("通道不存在: %s", id)
	}

	return nil
}

func (r *channelRepository) GetByID(ctx context.Context, id string) (*model.Channel, error) {
	query := `SELECT id, name, protocol, enable, config, fail_count, success_count, last_fail_time, next_retry_time, state, create_time, update_time FROM channels WHERE id=?`

	var row channelRow
	// 增加超时上下文，设置合理时长（如500ms-1s），避免无限等待
	ctx, cancel := context.WithTimeout(ctx, 1000*time.Millisecond)
	defer cancel() // 确保函数退出时释放资源
	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&row.ID, &row.Name, &row.Protocol, &row.Enable, &row.Config,
		&row.FailCount, &row.SuccessCount, &row.LastFailTime, &row.NextRetryTime,
		&row.State, &row.CreateTime, &row.UpdateTime,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("通道不存在: %s", id)
		}
		return nil, fmt.Errorf("查询通道失败: %w", err)
	}

	return row.toModel()
}

func (r *channelRepository) GetAll(ctx context.Context) ([]*model.Channel, error) {
	query := `SELECT id, name, protocol, enable, config, fail_count, success_count, last_fail_time, next_retry_time, state, create_time, update_time FROM channels ORDER BY create_time DESC`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("查询通道列表失败: %w", err)
	}
	defer rows.Close()

	var channels []*model.Channel
	for rows.Next() {
		var row channelRow
		if err := rows.Scan(
			&row.ID, &row.Name, &row.Protocol, &row.Enable, &row.Config,
			&row.FailCount, &row.SuccessCount, &row.LastFailTime, &row.NextRetryTime,
			&row.State, &row.CreateTime, &row.UpdateTime,
		); err != nil {
			return nil, fmt.Errorf("扫描通道行失败: %w", err)
		}

		channel, err := row.toModel()
		if err != nil {
			return nil, err
		}

		channels = append(channels, channel)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("遍历通道列表失败: %w", err)
	}

	return channels, nil
}

func (r *channelRepository) UpdateState(ctx context.Context, id string, state int) error {
	query := `UPDATE channels SET state=?, update_time=? WHERE id=?`
	now := time.Now().Format("2006-01-02 15:04:05")

	result, err := r.db.ExecContext(ctx, query, state, now, id)
	if err != nil {
		return fmt.Errorf("更新通道状态失败: %w", err)
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		return fmt.Errorf("通道不存在: %s", id)
	}

	return nil
}

func (r *channelRepository) UpdateRuntime(ctx context.Context, id string, failCount, successCount int, lastFailTime time.Time) error {
	query := `UPDATE channels SET fail_count=?, success_count=?, last_fail_time=?, update_time=? WHERE id=?`
	now := time.Now().Format("2006-01-02 15:04:05")

	var lastFailTimeStr sql.NullString
	if !lastFailTime.IsZero() {
		lastFailTimeStr = sql.NullString{
			String: lastFailTime.Format("2006-01-02 15:04:05"),
			Valid:  true,
		}
	}

	result, err := r.db.ExecContext(ctx, query, failCount, successCount, lastFailTimeStr, now, id)
	if err != nil {
		return fmt.Errorf("更新通道运行时数据失败: %w", err)
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		return fmt.Errorf("通道不存在: %s", id)
	}

	return nil
}
