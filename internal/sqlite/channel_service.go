package sqlite

import (
	"context"
	"database/sql"
	"edge-gateway/internal/model"
	"fmt"
	"time"
)

type ChannelService struct {
	channelRepo ChannelRepository
	deviceRepo  DeviceRepository
}

func NewChannelService() (*ChannelService, error) {
	channelRepo, err := NewChannelRepository()
	if err != nil {
		return nil, err
	}

	deviceRepo, err := NewDeviceRepository()
	if err != nil {
		return nil, err
	}

	return &ChannelService{
		channelRepo: channelRepo,
		deviceRepo:  deviceRepo,
	}, nil
}

func (s *ChannelService) GetChannelWithDevices(ctx context.Context, channelID string) (*model.Channel, error) {
	channel, err := s.channelRepo.GetByID(ctx, channelID)
	if err != nil {
		return nil, err
	}

	devices, err := s.deviceRepo.GetByChannelID(ctx, channelID)
	if err != nil {
		return nil, err
	}

	channel.Devices = make([]model.Device, len(devices))
	for i, dev := range devices {
		channel.Devices[i] = *dev
	}

	return channel, nil
}

func (s *ChannelService) GetAllChannelsWithDevices(ctx context.Context) ([]*model.Channel, error) {
	channels, err := s.channelRepo.GetAll(ctx)
	if err != nil {
		return nil, err
	}

	for _, channel := range channels {
		devices, err := s.deviceRepo.GetByChannelID(ctx, channel.ID)
		if err != nil {
			return nil, fmt.Errorf("获取通道 %s 的设备列表失败: %w", channel.ID, err)
		}

		channel.Devices = make([]model.Device, len(devices))
		for i, dev := range devices {
			channel.Devices[i] = *dev
		}
	}

	return channels, nil
}

func (s *ChannelService) CreateChannel(ctx context.Context, channel *model.Channel) error {
	manager, err := GetDBManager()
	if err != nil {
		return err
	}

	return manager.ExecuteInTransaction(ctx, func(tx *sql.Tx) error {
		row, err := modelToRow(channel)
		if err != nil {
			return err
		}

		query := `INSERT INTO channels (id, name, protocol, enable, config, fail_count, success_count, last_fail_time, next_retry_time, state, create_time, update_time) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

		_, err = tx.ExecContext(ctx, query,
			row.ID, row.Name, row.Protocol, row.Enable, row.Config,
			row.FailCount, row.SuccessCount, row.LastFailTime, row.NextRetryTime,
			row.State, time.Now().Format("2006-01-02 15:04:05"), row.UpdateTime,
		)

		return err
	})
}

func (s *ChannelService) GetDevicesByChannelID(ctx context.Context, channelID string) ([]*model.Device, error) {
	return s.deviceRepo.GetByChannelID(ctx, channelID)
}

func (s *ChannelService) DeleteChannel(ctx context.Context, channelID string) error {
	manager, err := GetDBManager()
	if err != nil {
		return err
	}

	return manager.ExecuteInTransaction(ctx, func(tx *sql.Tx) error {
		devices, err := s.deviceRepo.GetByChannelID(ctx, channelID)
		if err != nil {
			return err
		}

		for _, device := range devices {
			deleteQuery := `DELETE FROM points WHERE device_id=?`
			if _, err := tx.ExecContext(ctx, deleteQuery, device.ID); err != nil {
				return fmt.Errorf("删除点位失败: %w", err)
			}

			deleteQuery = `DELETE FROM devices WHERE id=?`
			if _, err := tx.ExecContext(ctx, deleteQuery, device.ID); err != nil {
				return fmt.Errorf("删除设备失败: %w", err)
			}
		}

		deleteQuery := `DELETE FROM channels WHERE id=?`
		if _, err := tx.ExecContext(ctx, deleteQuery, channelID); err != nil {
			return fmt.Errorf("删除通道失败: %w", err)
		}

		return nil
	})
}
