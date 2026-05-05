package registry

import (
	"fmt"
	"sync"

	"edge-gateway/internal/model"
	"go.uber.org/zap"
)

// ChannelRegistry 通道注册中心
// 职责：通道的增删改查和生命周期管理
type ChannelRegistry struct {
	channels map[string]*model.Channel // channelID -> channel
	mu       sync.RWMutex              // 读写锁保护 channels
	saveFunc func([]model.Channel) error // 保存回调函数
}

// NewChannelRegistry 创建通道注册中心
func NewChannelRegistry(saveFunc func([]model.Channel) error) *ChannelRegistry {
	return &ChannelRegistry{
		channels: make(map[string]*model.Channel),
		saveFunc: saveFunc,
	}
}

// AddChannel 添加通道
func (cr *ChannelRegistry) AddChannel(ch *model.Channel) error {
	cr.mu.Lock()
	defer cr.mu.Unlock()

	if _, exists := cr.channels[ch.ID]; exists {
		return fmt.Errorf("channel %s already exists", ch.ID)
	}

	cr.channels[ch.ID] = ch
	zap.L().Info("Channel added to registry",
		zap.String("channel_id", ch.ID),
		zap.String("name", ch.Name),
		zap.String("protocol", ch.Protocol))

	// 异步保存配置
	if cr.saveFunc != nil {
		go func() {
			if err := cr.persistChannels(); err != nil {
				zap.L().Error("Failed to persist channels after add", zap.Error(err))
			}
		}()
	}

	return nil
}

// RemoveChannel 移除通道
func (cr *ChannelRegistry) RemoveChannel(id string) (*model.Channel, error) {
	cr.mu.Lock()
	defer cr.mu.Unlock()

	ch, exists := cr.channels[id]
	if !exists {
		return nil, fmt.Errorf("channel %s not found", id)
	}

	delete(cr.channels, id)
	zap.L().Info("Channel removed from registry",
		zap.String("channel_id", id),
		zap.String("name", ch.Name))

	// 异步保存配置
	if cr.saveFunc != nil {
		go func() {
			if err := cr.persistChannels(); err != nil {
				zap.L().Error("Failed to persist channels after remove", zap.Error(err))
			}
		}()
	}

	return ch, nil
}

// UpdateChannel 更新通道
func (cr *ChannelRegistry) UpdateChannel(ch *model.Channel) error {
	cr.mu.Lock()
	defer cr.mu.Unlock()

	if _, exists := cr.channels[ch.ID]; !exists {
		return fmt.Errorf("channel %s not found", ch.ID)
	}

	oldCh := cr.channels[ch.ID]
	cr.channels[ch.ID] = ch

	zap.L().Info("Channel updated in registry",
		zap.String("channel_id", ch.ID),
		zap.String("name", ch.Name))

	// 异步保存配置
	if cr.saveFunc != nil {
		go func() {
			if err := cr.persistChannels(); err != nil {
				zap.L().Error("Failed to persist channels after update", zap.Error(err))
				// 回滚
				cr.channels[ch.ID] = oldCh
			}
		}()
	}

	return nil
}

// GetChannel 获取通道
// 返回通道的副本，避免外部修改
func (cr *ChannelRegistry) GetChannel(id string) *model.Channel {
	cr.mu.RLock()
	defer cr.mu.RUnlock()

	ch, exists := cr.channels[id]
	if !exists {
		return nil
	}

	// 返回副本
	chCopy := *ch
	return &chCopy
}

// ListChannels 列出所有通道
// 返回通道列表的副本
func (cr *ChannelRegistry) ListChannels() []model.Channel {
	cr.mu.RLock()
	defer cr.mu.RUnlock()

	result := make([]model.Channel, 0, len(cr.channels))
	for _, ch := range cr.channels {
		result = append(result, *ch)
	}

	return result
}

// HasChannel 检查通道是否存在
func (cr *ChannelRegistry) HasChannel(id string) bool {
	cr.mu.RLock()
	defer cr.mu.RUnlock()
	_, exists := cr.channels[id]
	return exists
}

// Count 获取通道数量
func (cr *ChannelRegistry) Count() int {
	cr.mu.RLock()
	defer cr.mu.RUnlock()
	return len(cr.channels)
}

// LoadChannels 批量加载通道（用于启动时从数据库加载）
func (cr *ChannelRegistry) LoadChannels(channels []*model.Channel) {
	cr.mu.Lock()
	defer cr.mu.Unlock()

	for _, ch := range channels {
		cr.channels[ch.ID] = ch
	}

	zap.L().Info("Channels loaded into registry",
		zap.Int("count", len(channels)))
}

// Clear 清空所有通道（用于测试或重置）
func (cr *ChannelRegistry) Clear() {
	cr.mu.Lock()
	defer cr.mu.Unlock()

	cr.channels = make(map[string]*model.Channel)
	zap.L().Info("All channels cleared from registry")
}

// persistChannels 持久化通道配置
func (cr *ChannelRegistry) persistChannels() error {
	if cr.saveFunc == nil {
		return nil
	}

	channels := cr.ListChannels()
	return cr.saveFunc(channels)
}

// SaveChannel 保存单个通道（别名方法，用于兼容）
func (cr *ChannelRegistry) SaveChannel(ch *model.Channel) error {
	// 检查是否存在
	cr.mu.RLock()
	_, exists := cr.channels[ch.ID]
	cr.mu.RUnlock()
	
	if exists {
		return cr.UpdateChannel(ch)
	}
	return cr.AddChannel(ch)
}

// DeleteChannel 删除单个通道（别名方法，用于兼容）
func (cr *ChannelRegistry) DeleteChannel(id string) error {
	_, err := cr.RemoveChannel(id)
	return err
}

// GetEnabledChannels 获取所有启用的通道
func (cr *ChannelRegistry) GetEnabledChannels() []model.Channel {
	cr.mu.RLock()
	defer cr.mu.RUnlock()

	result := make([]model.Channel, 0)
	for _, ch := range cr.channels {
		if ch.Enable {
			result = append(result, *ch)
		}
	}

	return result
}

// GetChannelsByProtocol 根据协议获取通道
func (cr *ChannelRegistry) GetChannelsByProtocol(protocol string) []model.Channel {
	cr.mu.RLock()
	defer cr.mu.RUnlock()

	result := make([]model.Channel, 0)
	for _, ch := range cr.channels {
		if ch.Protocol == protocol {
			result = append(result, *ch)
		}
	}

	return result
}
