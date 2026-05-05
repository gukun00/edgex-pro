package managers

import (
	"context"
	"edge-gateway/internal/model"
	"edge-gateway/internal/northbound/http"
	"edge-gateway/internal/northbound/mqtt"
	"fmt"
	"log"
)

func (nm *NorthboundManager) UpsertHTTPConfig(cfg model.HTTPConfig) error {
	nm.mu.Lock()
	defer nm.mu.Unlock()

	var oldCfg model.HTTPConfig
	found := false
	for i, c := range nm.config.HTTP {
		if c.ID == cfg.ID {
			oldCfg = c
			nm.config.HTTP[i] = cfg
			found = true
			break
		}
	}
	if !found {
		nm.config.HTTP = append(nm.config.HTTP, cfg)
	}

	// Diff Logic
	addedDevices := []string{}
	removedDevices := []string{}

	if found {
		for dID, enabled := range cfg.Devices {
			if enabled {
				if oldEnabled, ok := oldCfg.Devices[dID]; !ok || !oldEnabled {
					addedDevices = append(addedDevices, dID)
				}
			}
		}
		for dID, enabled := range oldCfg.Devices {
			if enabled {
				if newEnabled, ok := cfg.Devices[dID]; !ok || !newEnabled {
					removedDevices = append(removedDevices, dID)
				}
			}
		}
	} else {
		for dID, enabled := range cfg.Devices {
			if enabled {
				addedDevices = append(addedDevices, dID)
			}
		}
	}

	// 保存到数据库
	if nm.httpRepo != nil {
		ctx := context.Background()
		var err error
		if found {
			err = nm.httpRepo.Update(ctx, cfg)
		} else {
			err = nm.httpRepo.Create(ctx, cfg)
		}
		if err != nil {
			return fmt.Errorf("failed to save HTTP config to DB: %w", err)
		}
	}

	client, exists := nm.httpClients[cfg.ID]
	if !cfg.Enable {
		if exists {
			client.Stop()
			delete(nm.httpClients, cfg.ID)
		}
		return nil
	}

	// 异步启动客户端，不阻塞配置保存
	go func(config model.HTTPConfig, clientExists bool, existingClient *http.Client, addedDevs []string, removedDevs []string) {
		var targetClient *http.Client
		if !clientExists {
			newClient := http.NewClient(config, nm.storage)
			newClient.Start()
			nm.mu.Lock()
			nm.httpClients[config.ID] = newClient
			nm.mu.Unlock()
			targetClient = newClient
			log.Printf("HTTP client [%s] started successfully", config.Name)
		} else {
			existingClient.UpdateConfig(config)
			targetClient = existingClient
		}

		// Fire Events
		if targetClient != nil {
			for _, dID := range addedDevs {
				if dev := nm.findDevice(dID); dev != nil {
					targetClient.PublishDeviceLifecycle("add", *dev.(*model.Device))
				}
			}
			for _, dID := range removedDevs {
				if dev := nm.findDevice(dID); dev != nil {
					targetClient.PublishDeviceLifecycle("remove", *dev.(*model.Device))
				} else {
					targetClient.PublishDeviceLifecycle("remove", model.Device{ID: dID})
				}
			}
		}
	}(cfg, exists, client, addedDevices, removedDevices)

	return nil
}

// SetChannelManager sets the ChannelManager reference for device lookups
func (nm *NorthboundManager) SetChannelManager(cm *ChannelManager) {
	nm.cm = cm
}

// findDevice retrieves a device by ID from all channels via ChannelManager
func (nm *NorthboundManager) findDevice(dID string) any {
	if nm.cm == nil {
		return nil
	}

	nm.cm.mu.RLock()
	defer nm.cm.mu.RUnlock()

	// Search through all channels to find the device
	for _, ch := range nm.cm.channels {
		for i, dev := range ch.Devices {
			if dev.ID == dID {
				return &ch.Devices[i]
			}
		}
	}
	return nil
}

func (nm *NorthboundManager) DeleteHTTPConfig(id string) error {
	nm.mu.Lock()
	defer nm.mu.Unlock()

	if client, exists := nm.httpClients[id]; exists {
		client.Stop()
		delete(nm.httpClients, id)
	}

	// 从数据库中删除
	if nm.httpRepo != nil {
		ctx := context.Background()
		if err := nm.httpRepo.Delete(ctx, id); err != nil {
			return fmt.Errorf("failed to delete HTTP config from DB: %w", err)
		}
	}

	// 从内存配置中删除
	newConfigs := []model.HTTPConfig{}
	for _, c := range nm.config.HTTP {
		if c.ID != id {
			newConfigs = append(newConfigs, c)
		}
	}
	nm.config.HTTP = newConfigs

	return nil
}

// PublishHTTP sends a raw payload via a specific HTTP config
func (nm *NorthboundManager) PublishHTTP(configID string, payload []byte) error {
	nm.mu.RLock()
	defer nm.mu.RUnlock()

	if client, ok := nm.httpClients[configID]; ok {
		return client.Send(payload)
	}
	return fmt.Errorf("HTTP config %s not found or not running", configID)
}

// PublishMQTTClient publishes to a specific client
func (nm *NorthboundManager) PublishMQTTClient(clientID string, topic string, payload []byte) error {
	nm.mu.RLock()
	defer nm.mu.RUnlock()

	if client, ok := nm.mqttClients[clientID]; ok {
		return client.PublishRaw(topic, payload)
	}
	return fmt.Errorf("MQTT client %s not found", clientID)
}

func (nm *NorthboundManager) UpsertMQTTConfig(cfg model.MQTTConfig) error {
	nm.mu.Lock()
	defer nm.mu.Unlock()

	var oldCfg model.MQTTConfig
	found := false
	for i, c := range nm.config.MQTT {
		if c.ID == cfg.ID {
			oldCfg = c
			nm.config.MQTT[i] = cfg
			found = true
			break
		}
	}
	if !found {
		nm.config.MQTT = append(nm.config.MQTT, cfg)
	}

	// Diff Logic - detect added and removed devices
	addedDevices := []string{}
	removedDevices := []string{}

	if found {
		for dID, devCfg := range cfg.Devices {
			if devCfg.Enable {
				if oldDevCfg, ok := oldCfg.Devices[dID]; !ok || !oldDevCfg.Enable {
					addedDevices = append(addedDevices, dID)
				}
			}
		}
		for dID, devCfg := range oldCfg.Devices {
			if devCfg.Enable {
				if newDevCfg, ok := cfg.Devices[dID]; !ok || !newDevCfg.Enable {
					removedDevices = append(removedDevices, dID)
				}
			}
		}
	} else {
		// New config - all enabled devices are "added"
		for dID, devCfg := range cfg.Devices {
			if devCfg.Enable {
				addedDevices = append(addedDevices, dID)
			}
		}
	}

	// 保存到数据库
	if nm.mqttRepo != nil {
		ctx := context.Background()
		var err error
		if found {
			err = nm.mqttRepo.Update(ctx, cfg)
		} else {
			err = nm.mqttRepo.Create(ctx, cfg)
		}
		if err != nil {
			return fmt.Errorf("failed to save MQTT config to DB: %w", err)
		}
	}

	client, exists := nm.mqttClients[cfg.ID]
	if !cfg.Enable {
		if exists {
			client.Stop()
			delete(nm.mqttClients, cfg.ID)
		}
		return nil
	}

	// 异步启动客户端，不阻塞配置保存
	go func(config model.MQTTConfig, clientExists bool, existingClient *mqtt.Client, addedDevs []string, removedDevs []string) {
		var targetClient *mqtt.Client
		if !clientExists {
			newClient := mqtt.NewClient(config, nm.sb, nm.storage)
			if err := newClient.Start(); err != nil {
				log.Printf("Failed to start MQTT client [%s]: %v (config saved, will retry on next restart)", config.Name, err)
				return
			}
			nm.mu.Lock()
			nm.mqttClients[config.ID] = newClient
			nm.mu.Unlock()
			targetClient = newClient
			log.Printf("MQTT client [%s] started successfully", config.Name)
		} else {
			existingClient.UpdateConfig(config)
			targetClient = existingClient
		}

		// Fire device lifecycle events
		if targetClient != nil {
			for _, dID := range addedDevs {
				if dev := nm.findDevice(dID); dev != nil {
					targetClient.PublishDeviceLifecycle("add", *dev.(*model.Device))
				}
			}
			for _, dID := range removedDevs {
				if dev := nm.findDevice(dID); dev != nil {
					targetClient.PublishDeviceLifecycle("remove", *dev.(*model.Device))
				} else {
					targetClient.PublishDeviceLifecycle("remove", model.Device{ID: dID})
				}
			}
		}
	}(cfg, exists, client, addedDevices, removedDevices)

	return nil
}
