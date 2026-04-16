package core

import (
	"context"
	"edge-gateway/internal/model"
	"edge-gateway/internal/northbound/http"
	"edge-gateway/internal/northbound/mqtt"
	"edge-gateway/internal/northbound/opcua"
	"edge-gateway/internal/northbound/sparkplugb"
	"edge-gateway/internal/northbound/tdengine"
	"edge-gateway/internal/sqlite"
	"edge-gateway/internal/storage"
	"fmt"
	"log"
	"sync"
	"time"
)

type NorthboundStatus struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Type   string `json:"type"`
	Status string `json:"status"`
}

type NorthboundManager struct {
	config           model.NorthboundConfig
	mqttClients      map[string]*mqtt.Client
	httpClients      map[string]*http.Client
	opcuaServers     map[string]*opcua.Server
	sparkplugClients map[string]*sparkplugb.Client
	tdengineClients  map[string]*tdengine.Client
	pipeline         *DataPipeline
	sb               model.SouthboundManager
	cm               *ChannelManager // Reference to ChannelManager for device lookups
	storage          *storage.Storage
	ctx              context.Context
	cancel           context.CancelFunc
	mu               sync.RWMutex

	// SQLite Repositories
	mqttRepo       sqlite.NorthboundMQTTRepository
	httpRepo       sqlite.NorthboundHTTPRepository
	opcuaRepo      sqlite.NorthboundOPCUARepository
	sparkplugbRepo sqlite.NorthboundSparkplugBRepository
	tdengineRepo   sqlite.NorthboundTDengineRepository
}

func NewNorthboundManager(cfg model.NorthboundConfig, pipeline *DataPipeline, sb model.SouthboundManager, s *storage.Storage) *NorthboundManager {
	ctx, cancel := context.WithCancel(context.Background())

	// 初始化 Repositories
	mqttRepo, _ := sqlite.NewNorthboundMQTTRepository()
	httpRepo, _ := sqlite.NewNorthboundHTTPRepository()
	opcuaRepo, _ := sqlite.NewNorthboundOPCUARepository()
	sparkplugbRepo, _ := sqlite.NewNorthboundSparkplugBRepository()
	tdengineRepo, _ := sqlite.NewNorthboundTDengineRepository()

	return &NorthboundManager{
		config:           cfg,
		mqttClients:      make(map[string]*mqtt.Client),
		httpClients:      make(map[string]*http.Client),
		opcuaServers:     make(map[string]*opcua.Server),
		sparkplugClients: make(map[string]*sparkplugb.Client),
		tdengineClients:  make(map[string]*tdengine.Client),
		pipeline:         pipeline,
		sb:               sb,
		cm:               nil, // Set via SetChannelManager
		storage:          s,
		ctx:              ctx,
		cancel:           cancel,
		mqttRepo:         mqttRepo,
		httpRepo:         httpRepo,
		opcuaRepo:        opcuaRepo,
		sparkplugbRepo:   sparkplugbRepo,
		tdengineRepo:     tdengineRepo,
	}
}

func (nm *NorthboundManager) GetNorthboundStats() []NorthboundStatus {
	nm.mu.RLock()
	defer nm.mu.RUnlock()

	var stats []NorthboundStatus

	// MQTT
	for _, cfg := range nm.config.MQTT {
		status := "Stopped"
		if !cfg.Enable {
			status = "Disabled"
		} else if _, ok := nm.mqttClients[cfg.ID]; ok {
			status = "Running"
		}
		stats = append(stats, NorthboundStatus{
			ID:     cfg.ID,
			Name:   cfg.Name,
			Type:   "MQTT",
			Status: status,
		})
	}

	// OPC UA
	for _, cfg := range nm.config.OPCUA {
		status := "Stopped"
		if !cfg.Enable {
			status = "Disabled"
		} else if _, ok := nm.opcuaServers[cfg.ID]; ok {
			status = "Running"
		}
		stats = append(stats, NorthboundStatus{
			ID:     cfg.ID,
			Name:   cfg.Name,
			Type:   "OPC UA",
			Status: status,
		})
	}

	// SparkplugB
	for _, cfg := range nm.config.SparkplugB {
		status := "Stopped"
		if !cfg.Enable {
			status = "Disabled"
		} else if _, ok := nm.sparkplugClients[cfg.ID]; ok {
			status = "Running"
		}
		stats = append(stats, NorthboundStatus{
			ID:     cfg.ID,
			Name:   cfg.Name,
			Type:   "SparkplugB",
			Status: status,
		})
	}

	return stats
}

func (nm *NorthboundManager) Start() {
	nm.mu.Lock()
	defer nm.mu.Unlock()

	// Start MQTT Clients
	for _, cfg := range nm.config.MQTT {
		if cfg.Enable {
			client := mqtt.NewClient(cfg, nm.sb, nm.storage)
			if err := client.Start(); err != nil {
				log.Printf("Failed to start MQTT client [%s]: %v", cfg.Name, err)
			} else {
				log.Printf("Northbound MQTT client [%s] started", cfg.Name)
				nm.mqttClients[cfg.ID] = client
			}
		}
	}

	// Start HTTP Clients
	for _, cfg := range nm.config.HTTP {
		if cfg.Enable {
			client := http.NewClient(cfg, nm.storage)
			client.Start()
			nm.httpClients[cfg.ID] = client
			log.Printf("Northbound HTTP client [%s] started", cfg.Name)
		}
	}

	// Start OPC UA Servers
	for _, cfg := range nm.config.OPCUA {
		if cfg.Enable {
			server := opcua.NewServer(cfg, nm.sb)
			if err := server.Start(); err != nil {
				log.Printf("Failed to start OPC UA server [%s]: %v", cfg.Name, err)
			} else {
				log.Printf("Northbound OPC UA server [%s] started", cfg.Name)
				nm.opcuaServers[cfg.ID] = server
			}
		}
	}

	// Start SparkplugB Clients
	for _, cfg := range nm.config.SparkplugB {
		if cfg.Enable {
			client := sparkplugb.NewClient(cfg)
			if err := client.Start(); err != nil {
				log.Printf("Failed to start Sparkplug B client [%s]: %v", cfg.Name, err)
			} else {
				log.Printf("Northbound Sparkplug B client [%s] started", cfg.Name)
				nm.sparkplugClients[cfg.ID] = client
			}
		}
	}

	// Start TDengine Clients
	for _, cfg := range nm.config.TDengine {
		if cfg.Enable {
			client := tdengine.NewClient(cfg)
			if err := client.Start(); err != nil {
				log.Printf("Failed to start TDengine client [%s]: %v", cfg.Name, err)
			} else {
				log.Printf("Northbound TDengine client [%s] started", cfg.Name)
				nm.tdengineClients[cfg.ID] = client
			}
		}
	}

	// Subscribe to pipeline
	nm.pipeline.AddHandler(nm.handleValue)
}

func (nm *NorthboundManager) handleValue(v model.Value) {
	nm.mu.RLock()
	defer nm.mu.RUnlock()

	for _, client := range nm.mqttClients {
		client.Publish(v)
	}
	for _, server := range nm.opcuaServers {
		server.Update(v)
	}
	for _, client := range nm.sparkplugClients {
		client.Publish(v)
	}
	for _, client := range nm.tdengineClients {
		client.Write(v)
	}
}

// OnDeviceStatusChange handles device status changes and notifies northbound clients
// It publishes status to all configured endpoints that have this device mapped
func (nm *NorthboundManager) OnDeviceStatusChange(deviceID string, status int) {
	nm.mu.RLock()
	defer nm.mu.RUnlock()

	// Filter by device mapping
	for _, cfg := range nm.config.MQTT {
		if client, ok := nm.mqttClients[cfg.ID]; ok {
			// Check if device is mapped to this config
			if cfg.Devices == nil || len(cfg.Devices) == 0 {
				// Empty mapping means all devices
				client.PublishDeviceStatus(deviceID, status)
			} else if devCfg, exists := cfg.Devices[deviceID]; exists && devCfg.Enable {
				client.PublishDeviceStatus(deviceID, status)
			}
		}
	}

	for _, cfg := range nm.config.HTTP {
		if client, ok := nm.httpClients[cfg.ID]; ok {
			// Check if device is mapped to this config
			if cfg.Devices == nil || len(cfg.Devices) == 0 {
				client.PublishDeviceStatus(deviceID, status)
			} else if enabled, exists := cfg.Devices[deviceID]; exists && enabled {
				client.PublishDeviceStatus(deviceID, status)
			}
		}
	}
}

// PublishMQTT publishes a message to a specific MQTT client or all if clientID is empty
func (nm *NorthboundManager) PublishMQTT(clientID string, topic string, payload []byte) error {
	nm.mu.RLock()
	defer nm.mu.RUnlock()

	if clientID != "" {
		if client, ok := nm.mqttClients[clientID]; ok {
			return client.PublishRaw(topic, payload)
		}
		return fmt.Errorf("MQTT client %s not found", clientID)
	}

	// If no client ID specified, try to publish to first available or all?
	// For now, let's say if no client ID, we pick the first one.
	for _, client := range nm.mqttClients {
		return client.PublishRaw(topic, payload)
	}
	return fmt.Errorf("no active MQTT clients")
}

func (nm *NorthboundManager) GetOPCUAStats(id string) (opcua.Stats, error) {
	nm.mu.RLock()
	defer nm.mu.RUnlock()

	if server, ok := nm.opcuaServers[id]; ok {
		return server.GetStats(), nil
	}
	return opcua.Stats{}, fmt.Errorf("OPC UA server %s not found or not running", id)
}

func (nm *NorthboundManager) GetMQTTStats(id string) (mqtt.MQTTStats, error) {
	nm.mu.RLock()
	defer nm.mu.RUnlock()

	if client, ok := nm.mqttClients[id]; ok {
		return client.GetStats(), nil
	}
	return mqtt.MQTTStats{}, fmt.Errorf("MQTT client %s not found or not running", id)
}

func (nm *NorthboundManager) Stop() {
	nm.cancel()
	nm.mu.Lock()
	defer nm.mu.Unlock()

	for _, client := range nm.mqttClients {
		client.Stop()
	}
	for _, client := range nm.httpClients {
		client.Stop()
	}
	for _, server := range nm.opcuaServers {
		server.Stop()
	}
	for _, client := range nm.sparkplugClients {
		client.Stop()
	}
}

func (nm *NorthboundManager) GetConfig() model.NorthboundConfig {
	// 从数据库实时读取配置，保证数据一致性
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var config model.NorthboundConfig

	// 加载 MQTT 配置
	if nm.mqttRepo != nil {
		mqttConfigs, err := nm.mqttRepo.GetAll(ctx)
		if err != nil {
			log.Printf("Failed to load MQTT configs from DB: %v", err)
		} else {
			config.MQTT = mqttConfigs
		}
	}

	// 加载 HTTP 配置
	if nm.httpRepo != nil {
		httpConfigs, err := nm.httpRepo.GetAll(ctx)
		if err != nil {
			log.Printf("Failed to load HTTP configs from DB: %v", err)
		} else {
			config.HTTP = httpConfigs
		}
	}

	// 加载 OPC UA 配置
	if nm.opcuaRepo != nil {
		opcuaConfigs, err := nm.opcuaRepo.GetAll(ctx)
		if err != nil {
			log.Printf("Failed to load OPC UA configs from DB: %v", err)
		} else {
			config.OPCUA = opcuaConfigs
		}
	}

	// 加载 Sparkplug B 配置
	if nm.sparkplugbRepo != nil {
		sparkplugConfigs, err := nm.sparkplugbRepo.GetAll(ctx)
		if err != nil {
			log.Printf("Failed to load Sparkplug B configs from DB: %v", err)
		} else {
			config.SparkplugB = sparkplugConfigs
		}
	}

	//加载TDengine 配置
	if nm.tdengineRepo != nil {
		tdengineConfigs, err := nm.tdengineRepo.GetAll(ctx)
		if err != nil {
			log.Printf("Failed to load TDengine configs from DB: %v", err)
		} else {
			config.TDengine = tdengineConfigs
		}
	}

	// 添加实时状态信息
	nm.mu.RLock()
	status := make(map[string]int)
	for id, client := range nm.mqttClients {
		status[id] = client.GetStatus()
	}
	for id, client := range nm.sparkplugClients {
		status[id] = client.GetStatus()
	}
	nm.mu.RUnlock()

	config.Status = status
	return config
}

// MQTT Operations (Implemented in northbound_manager_ext.go)

// UpsertMQTTConfig updates or inserts MQTT configuration and handles device lifecycle events
// See northbound_manager_ext.go for implementation

func (nm *NorthboundManager) DeleteMQTTConfig(id string) error {
	nm.mu.Lock()
	defer nm.mu.Unlock()

	// Remove from runtime
	if client, exists := nm.mqttClients[id]; exists {
		client.Stop()
		delete(nm.mqttClients, id)
	}

	// 从数据库中删除
	if nm.mqttRepo != nil {
		ctx := context.Background()
		if err := nm.mqttRepo.Delete(ctx, id); err != nil {
			return fmt.Errorf("failed to delete MQTT config from DB: %w", err)
		}
	}

	// Remove from config
	newConfigs := []model.MQTTConfig{}
	for _, c := range nm.config.MQTT {
		if c.ID != id {
			newConfigs = append(newConfigs, c)
		}
	}
	nm.config.MQTT = newConfigs

	return nil
}

// UpsertSparkplugBConfig SparkplugB Operations
func (nm *NorthboundManager) UpsertSparkplugBConfig(cfg model.SparkplugBConfig) error {
	nm.mu.Lock()
	defer nm.mu.Unlock()

	found := false
	for i, c := range nm.config.SparkplugB {
		if c.ID == cfg.ID {
			nm.config.SparkplugB[i] = cfg
			found = true
			break
		}
	}
	if !found {
		nm.config.SparkplugB = append(nm.config.SparkplugB, cfg)
	}

	// 保存到数据库
	if nm.sparkplugbRepo != nil {
		ctx := context.Background()
		var err error
		if found {
			err = nm.sparkplugbRepo.Update(ctx, cfg)
		} else {
			err = nm.sparkplugbRepo.Create(ctx, cfg)
		}
		if err != nil {
			return fmt.Errorf("failed to save Sparkplug B config to DB: %w", err)
		}
	}

	client, exists := nm.sparkplugClients[cfg.ID]

	if !cfg.Enable {
		if exists {
			client.Stop()
			delete(nm.sparkplugClients, cfg.ID)
		}
		return nil
	}

	// 异步启动客户端，不阻塞配置保存
	go func(config model.SparkplugBConfig, clientExists bool, existingClient *sparkplugb.Client) {
		if !clientExists {
			newClient := sparkplugb.NewClient(config)
			if err := newClient.Start(); err != nil {
				log.Printf("Failed to start Sparkplug B client [%s]: %v (config saved, will retry on next restart)", config.Name, err)
				return
			}
			nm.mu.Lock()
			nm.sparkplugClients[config.ID] = newClient
			nm.mu.Unlock()
			log.Printf("Sparkplug B client [%s] started successfully", config.Name)
		} else {
			if err := existingClient.UpdateConfig(config); err != nil {
				log.Printf("Failed to update Sparkplug B client [%s]: %v", config.Name, err)
			}
		}
	}(cfg, exists, client)

	return nil
}

func (nm *NorthboundManager) DeleteSparkplugBConfig(id string) error {
	nm.mu.Lock()
	defer nm.mu.Unlock()

	if client, exists := nm.sparkplugClients[id]; exists {
		client.Stop()
		delete(nm.sparkplugClients, id)
	}

	// 从数据库中删除
	if nm.sparkplugbRepo != nil {
		ctx := context.Background()
		if err := nm.sparkplugbRepo.Delete(ctx, id); err != nil {
			return fmt.Errorf("failed to delete Sparkplug B config from DB: %w", err)
		}
	}

	newConfigs := []model.SparkplugBConfig{}
	for _, c := range nm.config.SparkplugB {
		if c.ID != id {
			newConfigs = append(newConfigs, c)
		}
	}
	nm.config.SparkplugB = newConfigs

	return nil
}

// OPC UA Operations

func (nm *NorthboundManager) UpsertOPCUAConfig(cfg model.OPCUAConfig) error {
	nm.mu.Lock()
	defer nm.mu.Unlock()

	found := false
	for i, c := range nm.config.OPCUA {
		if c.ID == cfg.ID {
			nm.config.OPCUA[i] = cfg
			found = true
			break
		}
	}
	if !found {
		nm.config.OPCUA = append(nm.config.OPCUA, cfg)
	}

	// 保存到数据库
	if nm.opcuaRepo != nil {
		ctx := context.Background()
		var err error
		if found {
			err = nm.opcuaRepo.Update(ctx, cfg)
		} else {
			err = nm.opcuaRepo.Create(ctx, cfg)
		}
		if err != nil {
			return fmt.Errorf("failed to save OPC UA config to DB: %w", err)
		}
	}

	server, exists := nm.opcuaServers[cfg.ID]

	if !cfg.Enable {
		if exists {
			server.Stop()
			delete(nm.opcuaServers, cfg.ID)
		}
		return nil
	}

	// 异步启动服务器，不阻塞配置保存
	go func(config model.OPCUAConfig, serverExists bool, existingServer *opcua.Server) {
		if !serverExists {
			newServer := opcua.NewServer(config, nm.sb)
			if err := newServer.Start(); err != nil {
				log.Printf("Failed to start OPC UA server [%s]: %v (config saved, will retry on next restart)", config.Name, err)
				return
			}
			nm.mu.Lock()
			nm.opcuaServers[config.ID] = newServer
			nm.mu.Unlock()
			log.Printf("OPC UA server [%s] started successfully", config.Name)
		} else {
			if err := existingServer.UpdateConfig(config); err != nil {
				log.Printf("Failed to update OPC UA server [%s]: %v", config.Name, err)
			}
		}
	}(cfg, exists, server)

	return nil
}

func (nm *NorthboundManager) DeleteOPCUAConfig(id string) error {
	nm.mu.Lock()
	defer nm.mu.Unlock()

	if server, exists := nm.opcuaServers[id]; exists {
		server.Stop()
		delete(nm.opcuaServers, id)
	}

	// 从数据库中删除
	if nm.opcuaRepo != nil {
		ctx := context.Background()
		if err := nm.opcuaRepo.Delete(ctx, id); err != nil {
			return fmt.Errorf("failed to delete OPC UA config from DB: %w", err)
		}
	}

	newConfigs := []model.OPCUAConfig{}
	for _, c := range nm.config.OPCUA {
		if c.ID != id {
			newConfigs = append(newConfigs, c)
		}
	}
	nm.config.OPCUA = newConfigs

	return nil
}

// LoadConfigFromDB 从数据库加载北向配置
func (nm *NorthboundManager) LoadConfigFromDB(ctx context.Context) error {
	nm.mu.Lock()
	defer nm.mu.Unlock()

	var config model.NorthboundConfig

	// 加载 MQTT 配置
	if nm.mqttRepo != nil {
		mqttConfigs, err := nm.mqttRepo.GetAll(ctx)
		if err != nil {
			log.Printf("Failed to load MQTT configs from DB: %v", err)
		} else {
			config.MQTT = mqttConfigs
			log.Printf("Loaded %d MQTT configs from database", len(mqttConfigs))
		}
	}

	// 加载 HTTP 配置
	if nm.httpRepo != nil {
		httpConfigs, err := nm.httpRepo.GetAll(ctx)
		if err != nil {
			log.Printf("Failed to load HTTP configs from DB: %v", err)
		} else {
			config.HTTP = httpConfigs
			log.Printf("Loaded %d HTTP configs from database", len(httpConfigs))
		}
	}

	// 加载 OPC UA 配置
	if nm.opcuaRepo != nil {
		opcuaConfigs, err := nm.opcuaRepo.GetAll(ctx)
		if err != nil {
			log.Printf("Failed to load OPC UA configs from DB: %v", err)
		} else {
			config.OPCUA = opcuaConfigs
			log.Printf("Loaded %d OPC UA configs from database", len(opcuaConfigs))
		}
	}

	// 加载 Sparkplug B 配置
	if nm.sparkplugbRepo != nil {
		sparkplugConfigs, err := nm.sparkplugbRepo.GetAll(ctx)
		if err != nil {
			log.Printf("Failed to load Sparkplug B configs from DB: %v", err)
		} else {
			config.SparkplugB = sparkplugConfigs
			log.Printf("Loaded %d Sparkplug B configs from database", len(sparkplugConfigs))
		}
	}

	nm.config = config
	return nil
}

// UpdateConfig 更新北向配置并重启相关客户端/服务器
func (nm *NorthboundManager) UpdateConfig(newConfig model.NorthboundConfig) {
	nm.mu.Lock()
	defer nm.mu.Unlock()

	// 保存旧配置用于比较
	oldConfig := nm.config

	// 更新配置
	nm.config = newConfig

	// 处理 MQTT 配置变更
	nm.updateMQTTClients(oldConfig.MQTT, newConfig.MQTT)

	// 处理 HTTP 配置变更
	nm.updateHTTPClients(oldConfig.HTTP, newConfig.HTTP)

	// 处理 OPC UA 配置变更
	nm.updateOPCUAServers(oldConfig.OPCUA, newConfig.OPCUA)

	// 处理 SparkplugB 配置变更
	nm.updateSparkplugBClients(oldConfig.SparkplugB, newConfig.SparkplugB)
}

// updateMQTTClients 更新 MQTT 客户端
func (nm *NorthboundManager) updateMQTTClients(oldConfigs, newConfigs []model.MQTTConfig) {
	// 停止已删除或禁用的客户端
	for _, oldCfg := range oldConfigs {
		if client, exists := nm.mqttClients[oldCfg.ID]; exists {
			// 检查是否在新配置中
			found := false
			for _, newCfg := range newConfigs {
				if newCfg.ID == oldCfg.ID {
					found = true
					if !newCfg.Enable {
						client.Stop()
						delete(nm.mqttClients, oldCfg.ID)
					}
					break
				}
			}
			if !found {
				client.Stop()
				delete(nm.mqttClients, oldCfg.ID)
			}
		}
	}

	// 启动或更新新的客户端
	for _, newCfg := range newConfigs {
		if newCfg.Enable {
			if client, exists := nm.mqttClients[newCfg.ID]; exists {
				// 更新现有客户端
				client.UpdateConfig(newCfg)
			} else {
				// 创建新客户端
				client := mqtt.NewClient(newCfg, nm.sb, nm.storage)
				if err := client.Start(); err != nil {
					log.Printf("Failed to start MQTT client [%s]: %v", newCfg.Name, err)
				} else {
					log.Printf("Northbound MQTT client [%s] started", newCfg.Name)
					nm.mqttClients[newCfg.ID] = client
				}
			}
		}
	}
}

// updateHTTPClients 更新 HTTP 客户端
func (nm *NorthboundManager) updateHTTPClients(oldConfigs, newConfigs []model.HTTPConfig) {
	// 停止已删除或禁用的客户端
	for _, oldCfg := range oldConfigs {
		if client, exists := nm.httpClients[oldCfg.ID]; exists {
			// 检查是否在新配置中
			found := false
			for _, newCfg := range newConfigs {
				if newCfg.ID == oldCfg.ID {
					found = true
					if !newCfg.Enable {
						client.Stop()
						delete(nm.httpClients, oldCfg.ID)
					}
					break
				}
			}
			if !found {
				client.Stop()
				delete(nm.httpClients, oldCfg.ID)
			}
		}
	}

	// 启动或更新新的客户端
	for _, newCfg := range newConfigs {
		if newCfg.Enable {
			if client, exists := nm.httpClients[newCfg.ID]; exists {
				// 更新现有客户端
				client.UpdateConfig(newCfg)
			} else {
				// 创建新客户端
				client := http.NewClient(newCfg, nm.storage)
				client.Start()
				nm.httpClients[newCfg.ID] = client
				log.Printf("Northbound HTTP client [%s] started", newCfg.Name)
			}
		}
	}
}

// updateOPCUAServers 更新 OPC UA 服务器
func (nm *NorthboundManager) updateOPCUAServers(oldConfigs, newConfigs []model.OPCUAConfig) {
	// 停止已删除或禁用的服务器
	for _, oldCfg := range oldConfigs {
		if server, exists := nm.opcuaServers[oldCfg.ID]; exists {
			// 检查是否在新配置中
			found := false
			for _, newCfg := range newConfigs {
				if newCfg.ID == oldCfg.ID {
					found = true
					if !newCfg.Enable {
						server.Stop()
						delete(nm.opcuaServers, oldCfg.ID)
					}
					break
				}
			}
			if !found {
				server.Stop()
				delete(nm.opcuaServers, oldCfg.ID)
			}
		}
	}

	// 启动或更新新的服务器
	for _, newCfg := range newConfigs {
		if newCfg.Enable {
			if server, exists := nm.opcuaServers[newCfg.ID]; exists {
				// 更新现有服务器
				server.UpdateConfig(newCfg)
			} else {
				// 创建新服务器
				server := opcua.NewServer(newCfg, nm.sb)
				if err := server.Start(); err != nil {
					log.Printf("Failed to start OPC UA server [%s]: %v", newCfg.Name, err)
				} else {
					log.Printf("Northbound OPC UA server [%s] started", newCfg.Name)
					nm.opcuaServers[newCfg.ID] = server
				}
			}
		}
	}
}

// updateSparkplugBClients 更新 SparkplugB 客户端
func (nm *NorthboundManager) updateSparkplugBClients(oldConfigs, newConfigs []model.SparkplugBConfig) {
	// 停止已删除或禁用的客户端
	for _, oldCfg := range oldConfigs {
		if client, exists := nm.sparkplugClients[oldCfg.ID]; exists {
			// 检查是否在新配置中
			found := false
			for _, newCfg := range newConfigs {
				if newCfg.ID == oldCfg.ID {
					found = true
					if !newCfg.Enable {
						client.Stop()
						delete(nm.sparkplugClients, oldCfg.ID)
					}
					break
				}
			}
			if !found {
				client.Stop()
				delete(nm.sparkplugClients, oldCfg.ID)
			}
		}
	}

	// 启动或更新新的客户端
	for _, newCfg := range newConfigs {
		if newCfg.Enable {
			if client, exists := nm.sparkplugClients[newCfg.ID]; exists {
				// 更新现有客户端
				client.UpdateConfig(newCfg)
			} else {
				// 创建新客户端
				client := sparkplugb.NewClient(newCfg)
				if err := client.Start(); err != nil {
					log.Printf("Failed to start Sparkplug B client [%s]: %v", newCfg.Name, err)
				} else {
					log.Printf("Northbound Sparkplug B client [%s] started", newCfg.Name)
					nm.sparkplugClients[newCfg.ID] = client
				}
			}
		}
	}
}

// TDengine Operations

func (nm *NorthboundManager) UpsertTDengineConfig(cfg model.TDengineConfig) error {
	nm.mu.Lock()
	defer nm.mu.Unlock()

	found := false
	for i, c := range nm.config.TDengine {
		if c.ID == cfg.ID {
			nm.config.TDengine[i] = cfg
			found = true
			break
		}
	}
	if !found {
		nm.config.TDengine = append(nm.config.TDengine, cfg)
	}

	// 保存到数据库
	if nm.tdengineRepo != nil {
		ctx := context.Background()
		var err error
		if found {
			err = nm.tdengineRepo.Update(ctx, cfg)
		} else {
			err = nm.tdengineRepo.Create(ctx, cfg)
		}
		if err != nil {
			return fmt.Errorf("failed to save TDengine config to DB: %w", err)
		}
	}

	client, exists := nm.tdengineClients[cfg.ID]

	if !cfg.Enable {
		if exists {
			client.Stop()
			delete(nm.tdengineClients, cfg.ID)
		}
		return nil
	}

	// 异步启动客户端，不阻塞配置保存
	go func(config model.TDengineConfig, clientExists bool, existingClient *tdengine.Client) {
		if !clientExists {
			newClient := tdengine.NewClient(config)
			if err := newClient.Start(); err != nil {
				log.Printf("Failed to start TDengine client [%s]: %v (config saved, will retry on next restart)", config.Name, err)
				return
			}
			nm.mu.Lock()
			nm.tdengineClients[config.ID] = newClient
			nm.mu.Unlock()
			log.Printf("TDengine client [%s] started successfully", config.Name)
		} else {
			if err := existingClient.UpdateConfig(config); err != nil {
				log.Printf("Failed to update TDengine client [%s]: %v", config.Name, err)
			}
		}
	}(cfg, exists, client)

	return nil
}

func (nm *NorthboundManager) DeleteTDengineConfig(id string) error {
	nm.mu.Lock()
	defer nm.mu.Unlock()

	if client, exists := nm.tdengineClients[id]; exists {
		client.Stop()
		delete(nm.tdengineClients, id)
	}

	// 从数据库中删除
	if nm.tdengineRepo != nil {
		ctx := context.Background()
		if err := nm.tdengineRepo.Delete(ctx, id); err != nil {
			return fmt.Errorf("failed to delete TDengine config from DB: %w", err)
		}
	}

	newConfigs := []model.TDengineConfig{}
	for _, c := range nm.config.TDengine {
		if c.ID != id {
			newConfigs = append(newConfigs, c)
		}
	}
	nm.config.TDengine = newConfigs

	return nil
}
