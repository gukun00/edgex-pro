package sqlite

import (
	"context"
	"database/sql"
	"edge-gateway/internal/model"
	"encoding/json"
	"fmt"
	"time"
)

type ChannelService struct {
	channelRepo ChannelRepository
	deviceRepo  DeviceRepository
	pointRepo   PointRepository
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

	pointRepo, err := NewPointRepository()
	if err != nil {
		return nil, err
	}

	return &ChannelService{
		channelRepo: channelRepo,
		deviceRepo:  deviceRepo,
		pointRepo:   pointRepo,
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

			// 从数据库加载该设备的点位
			points, err := s.pointRepo.GetByDeviceID(ctx, dev.ID)
			if err != nil {
				return nil, fmt.Errorf("获取设备 %s 的点位失败: %w", dev.ID, err)
			}
			channel.Devices[i].Points = points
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
		if err != nil {
			return fmt.Errorf("插入通道失败: %w", err)
		}

		// 插入设备记录
		for _, device := range channel.Devices {
			// 序列化设备配置为 JSON
			var configJSON string
			if device.Config != nil {
				configBytes, err := json.Marshal(device.Config)
				if err != nil {
					return fmt.Errorf("序列化设备配置失败: %w", err)
				}
				configJSON = string(configBytes)
			}

			deviceQuery := `INSERT INTO devices (id, channel_id, name, enable, interval, config, create_time, update_time) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`
			_, err := tx.ExecContext(ctx, deviceQuery,
				device.ID, channel.ID, device.Name, device.Enable,
				int64(time.Duration(device.Interval).Milliseconds()), configJSON,
				time.Now().Format("2006-01-02 15:04:05"),
				time.Now().Format("2006-01-02 15:04:05"),
			)
			if err != nil {
				return fmt.Errorf("插入设备失败: %w", err)
			}

			// 插入点位
			for _, point := range device.Points {
				pointQuery := `INSERT INTO points (id, device_id, channel_id, name, address, data_type, readwrite, unit, scale, offset, group_name, report_mode, threshold_high, threshold_low, function_code, register_type, format, word_order, read_formula, write_formula, create_time, update_time) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
				_, err := tx.ExecContext(ctx, pointQuery,
					point.ID, device.ID, channel.ID, point.Name, point.Address,
					point.DataType, point.ReadWrite, point.Unit, point.Scale, point.Offset,
					point.Group, point.ReportMode,
					func() float64 {
						if point.Threshold != nil {
							return point.Threshold.High
						}
						return 0
					}(),
					func() float64 {
						if point.Threshold != nil {
							return point.Threshold.Low
						}
						return 0
					}(),
					point.FunctionCode, point.RegisterType.String(), // 转换为字符串
					point.Format, point.WordOrder, point.ReadFormula, point.WriteFormula,
					time.Now().Format("2006-01-02 15:04:05"),
					time.Now().Format("2006-01-02 15:04:05"),
				)
				if err != nil {
					return fmt.Errorf("插入点位失败: %w", err)
				}
			}
		}

		return nil
	})
}

// UpdateChannel 更新单个通道（包含设备和点位）
func (s *ChannelService) UpdateChannel(ctx context.Context, channel *model.Channel) error {
	manager, err := GetDBManager()
	if err != nil {
		return err
	}

	return manager.ExecuteInTransaction(ctx, func(tx *sql.Tx) error {
		// 1. 更新通道基本信息
		if err := s.channelRepo.Update(ctx, channel); err != nil {
			return fmt.Errorf("更新通道失败: %w", err)
		}

		// 2. 删除旧的设备记录
		deleteDevicesQuery := `DELETE FROM devices WHERE channel_id=?`
		if _, err := tx.ExecContext(ctx, deleteDevicesQuery, channel.ID); err != nil {
			return fmt.Errorf("删除旧设备记录失败: %w", err)
		}

		// 3. 插入新的设备记录和点位
		for _, device := range channel.Devices {
			// 序列化设备配置为 JSON
			var configJSON string
			if device.Config != nil {
				configBytes, err := json.Marshal(device.Config)
				if err != nil {
					return fmt.Errorf("序列化设备配置失败: %w", err)
				}
				configJSON = string(configBytes)
			}

			// 插入设备
			deviceQuery := `INSERT INTO devices (id, channel_id, name, enable, interval, config, create_time, update_time) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`
			_, err := tx.ExecContext(ctx, deviceQuery,
				device.ID, channel.ID, device.Name, device.Enable,
				int64(time.Duration(device.Interval).Milliseconds()), configJSON,
				time.Now().Format("2006-01-02 15:04:05"),
				time.Now().Format("2006-01-02 15:04:05"),
			)
			if err != nil {
				return fmt.Errorf("插入设备失败: %w", err)
			}

			// 插入点位
			for _, point := range device.Points {
				pointQuery := `INSERT INTO points (id, device_id, channel_id, name, address, data_type, readwrite, unit, scale, offset, group_name, report_mode, threshold_high, threshold_low, function_code, register_type, format, word_order, read_formula, write_formula, create_time, update_time) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
				_, err := tx.ExecContext(ctx, pointQuery,
					point.ID, device.ID, channel.ID, point.Name, point.Address,
					point.DataType, point.ReadWrite, point.Unit, point.Scale, point.Offset,
					point.Group, point.ReportMode,
					func() float64 {
						if point.Threshold != nil {
							return point.Threshold.High
						}
						return 0
					}(),
					func() float64 {
						if point.Threshold != nil {
							return point.Threshold.Low
						}
						return 0
					}(),
					point.FunctionCode, point.RegisterType.String(), // 转换为字符串
					point.Format, point.WordOrder, point.ReadFormula, point.WriteFormula,
					time.Now().Format("2006-01-02 15:04:05"),
					time.Now().Format("2006-01-02 15:04:05"),
				)
				if err != nil {
					return fmt.Errorf("插入点位失败: %w", err)
				}
			}
		}

		return nil
	})
}

func (s *ChannelService) GetDevicesByChannelID(ctx context.Context, channelID string) ([]*model.Device, error) {
	return s.deviceRepo.GetByChannelID(ctx, channelID)
}

/*
*
获取所有点位信息
*/
func (s *ChannelService) GetDeviceWithPoints(ctx context.Context, deviceID string) (*model.Device, []model.Point, error) {
	device, err := s.deviceRepo.GetByID(ctx, deviceID)
	if err != nil {
		return nil, nil, err
	}

	points, err := s.pointRepo.GetByDeviceID(ctx, deviceID)
	if err != nil {
		return nil, nil, fmt.Errorf("获取设备点位失败: %w", err)
	}

	return device, points, nil
}

func (s *ChannelService) GetChannelDeviceWithPoints(ctx context.Context, channelID, deviceID string) (*model.Channel, *model.Device, []model.Point, error) {
	channel, err := s.channelRepo.GetByID(ctx, channelID)
	if err != nil {
		return nil, nil, nil, err
	}

	device, err := s.deviceRepo.GetByID(ctx, deviceID)
	if err != nil {
		return nil, nil, nil, err
	}

	points, err := s.pointRepo.GetByChannelAndDevice(ctx, channelID, deviceID)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("获取设备点位失败: %w", err)
	}

	return channel, device, points, nil
}

func (s *ChannelService) UpdatePoint(ctx context.Context, point model.Point, deviceID, channelID string) error {
	return s.pointRepo.Update(ctx, point, deviceID, channelID)
}

func (s *ChannelService) DeletePoint(ctx context.Context, pointID, deviceID string) error {
	return s.pointRepo.Delete(ctx, pointID, deviceID)
}

func (s *ChannelService) DeletePointsBatch(ctx context.Context, pointIDs []string, deviceID string) error {
	return s.pointRepo.DeleteBatch(ctx, pointIDs, deviceID)
}

func (s *ChannelService) CreatePoint(ctx context.Context, point model.Point, deviceID, channelID string) error {
	return s.pointRepo.Create(ctx, point, deviceID, channelID)
}

func (s *ChannelService) DeleteChannel(ctx context.Context, channelID string) error {
	manager, err := GetDBManager()
	if err != nil {
		return err
	}

	return manager.ExecuteInTransaction(ctx, func(tx *sql.Tx) error {
		// 1. 直接删除该通道下所有设备的点位（不先查询）
		deletePointsQuery := `DELETE FROM points WHERE device_id IN (SELECT id FROM devices WHERE channel_id=?)`
		if _, err := tx.ExecContext(ctx, deletePointsQuery, channelID); err != nil {
			return fmt.Errorf("删除点位失败: %w", err)
		}

		// 2. 删除该通道下的所有设备
		deleteDevicesQuery := `DELETE FROM devices WHERE channel_id=?`
		if _, err := tx.ExecContext(ctx, deleteDevicesQuery, channelID); err != nil {
			return fmt.Errorf("删除设备失败: %w", err)
		}

		// 3. 删除通道本身
		deleteChannelQuery := `DELETE FROM channels WHERE id=?`
		if _, err := tx.ExecContext(ctx, deleteChannelQuery, channelID); err != nil {
			return fmt.Errorf("删除通道失败: %w", err)
		}

		return nil
	})
}
