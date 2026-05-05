package main

import (
	"context"
	"edge-gateway/internal/config"
	"edge-gateway/internal/core/managers"
	_ "edge-gateway/internal/driver/bacnet"
	_ "edge-gateway/internal/driver/dlt645"
	_ "edge-gateway/internal/driver/ethernetip"
	_ "edge-gateway/internal/driver/mitsubishi"
	_ "edge-gateway/internal/driver/modbus"
	_ "edge-gateway/internal/driver/omron"
	_ "edge-gateway/internal/driver/opcua"
	_ "edge-gateway/internal/driver/s7"
	"edge-gateway/internal/model"
	"edge-gateway/internal/pkg/logger"
	"edge-gateway/internal/server"
	"edge-gateway/internal/sqlite"
	"edge-gateway/internal/storage"
	"flag"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"go.uber.org/zap"
)

func main() {
	// Parse command-line flags
	confDir := flag.String("conf", "conf", "Path to configuration directory")
	flag.Parse()

	// Create LogBroadcaster
	logBroadcaster := logger.NewLogBroadcaster()

	// Init Logger (Console only for startup)
	logger.InitLogger("info", "", nil)
	zap.L().Info("Starting Industrial Edge Gateway...")

	// 1. Load Config using ConfigManager
	cfgManager, err := config.NewConfigManager(*confDir)
	if err != nil {
		zap.L().Fatal("Failed to load config", zap.Error(err))
	}
	cfg := cfgManager.GetConfig()

	// Re-init Logger with config and broadcaster
	// Ensure logs directory exists
	if err := os.MkdirAll("logs", 0755); err != nil {
		zap.L().Warn("Failed to create logs directory", zap.Error(err))
	}
	logger.InitLogger(cfg.Server.LogLevel, "logs/gateway.log", logBroadcaster)
	zap.L().Info("Logger initialized", zap.String("level", cfg.Server.LogLevel), zap.String("file", "logs/gateway.log"))

	// 2. Init Storage
	store, err := storage.NewStorage(cfg.Storage.Path)
	if err != nil {
		zap.L().Warn("Failed to init storage (continuing without storage)", zap.Error(err))
		store = nil
	}
	if store != nil {
		defer store.Close()
	}

	//3. Init Sqlite
	sqlite.CreateSQLiteDB()

	// 3. Init Core Components
	pipeline := managers.NewDataPipeline(100)

	// Register pipeline handlers
	// a. Save to storage
	pipeline.AddHandler(func(v model.Value) {
		if store != nil {
			if err := store.SaveValue(v); err != nil {
				zap.L().Error("Failed to save value", zap.Error(err))
			}
		}
	})

	// Init Edge Compute Manager
	ecm := managers.NewEdgeComputeManager(pipeline, store, func(rules []model.EdgeRule) error {
		cfg.EdgeRules = rules
		return config.SaveConfig(*confDir, cfg)
	})
	ecm.LoadRules(cfg.EdgeRules)
	ecm.Start()

	// 4. Init Channel Manager (Before Northbound)
	cm := managers.NewChannelManager(pipeline, func(channels []model.Channel) error {
		cfg.Channels = channels
		return config.SaveConfig(*confDir, cfg)
	})

	// 5. Init Northbound Manager
	nbm := managers.NewNorthboundManager(cfg.Northbound, pipeline, cm, store)
	nbm.SetChannelManager(cm)
	cm.SetStatusHandler(func(deviceID string, status int) {
		nbm.OnDeviceStatusChange(deviceID, status)
	})

	// 从数据库加载北向配置
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := nbm.LoadConfigFromDB(ctx); err != nil {
		zap.L().Warn("从数据库加载北向配置失败，使用配置文件", zap.Error(err))
	} else {
		zap.L().Info("从数据库加载北向配置成功")
	}

	// Connect Edge Compute to Northbound
	ecm.SetNorthboundManager(nbm)

	// Init System Manager
	sm := managers.NewSystemManager(cfg, *confDir)

	// Init Device Storage Manager
	dsm := managers.NewDeviceStorageManager(store, pipeline)
	// Initialize with loaded config
	for _, ch := range cfg.Channels {
		for _, dev := range ch.Devices {
			dsm.UpdateDeviceConfig(dev.ID, dev.Storage)
		}
	}

	// 4. Init Web Server
	srv := server.NewServer(cm, store, pipeline, nbm, ecm, sm, dsm, logBroadcaster)

	// Register pipeline handler for WebSocket broadcast
	pipeline.AddHandler(func(v model.Value) {
		srv.BroadcastValue(v)
	})

	pipeline.Start()

	// 6. Start Channels from Database (优先使用数据库数据)
	// 设置10秒超时,避免数据库查询无限等待
	ctx2, cancel2 := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel2()
	var channelsToStart []*model.Channel

	// 尝试从数据库加载通道
	dbChannels, err := sqlite.NewChannelService()
	if err == nil {
		dbChans, dbErr := dbChannels.GetAllChannelsWithDevices(ctx2)
		if dbErr == nil && len(dbChans) > 0 {
			zap.L().Info("从数据库加载通道", zap.Int("count", len(dbChans)))
			channelsToStart = dbChans
		} else {
			zap.L().Warn("从数据库加载通道失败,使用配置文件", zap.Error(dbErr))
			// 降级:使用配置文件
			for i := range cfg.Channels {
				channelsToStart = append(channelsToStart, &cfg.Channels[i])
			}
		}
	} else {
		zap.L().Warn("创建 ChannelService 失败,使用配置文件", zap.Error(err))
		// 降级:使用配置文件
		for i := range cfg.Channels {
			channelsToStart = append(channelsToStart, &cfg.Channels[i])
		}
	}

	// 启动所有通道
	for _, ch := range channelsToStart {
		if !ch.Enable {
			zap.L().Info("通道已禁用,跳过", zap.String("channel", ch.Name))
			continue
		}

		// 添加通道到管理器
		err := cm.AddChannel(ch)
		if err != nil {
			zap.L().Error("Failed to add channel", zap.String("channel", ch.Name), zap.Error(err))
			continue
		}

		// 启动通道采集
		err = cm.StartChannel(ch.ID)
		if err != nil {
			zap.L().Error("Failed to start channel", zap.String("channel", ch.Name), zap.Error(err))
		}
	}

	// Start Northbound Manager (after channels are loaded so OPC UA can build address space)
	nbm.Start()
	defer nbm.Stop()

	// 6. Start Web Server
	go func() {
		port := 8080
		if cfg.Server.Port != 0 {
			port = cfg.Server.Port
		}
		addr := ":" + strconv.Itoa(port)
		zap.L().Info("Web server starting", zap.String("addr", addr))
		if err := srv.Start(addr); err != nil {
			zap.L().Fatal("Web server failed", zap.Error(err))
		}
	}()

	// 7. Start config watcher for hot reload
	cfgManager.StartWatch(5 * time.Second)

	// 8. Handle config reload
	go func() {
		for range cfgManager.ReloadChan {
			zap.L().Info("Config reloaded, updating components...")
			newCfg := cfgManager.GetConfig()

			// Update Edge Compute rules
			ecm.LoadRules(newCfg.EdgeRules)

			// Update Northbound config
			nbm.UpdateConfig(newCfg.Northbound)

			// Update channels (add new ones, remove old ones, update existing ones)
			// This would require more complex logic, but for now we'll just log
			zap.L().Info("Channels config updated", zap.Int("count", len(newCfg.Channels)))

			// Update device storage configs
			for _, ch := range newCfg.Channels {
				for _, dev := range ch.Devices {
					dsm.UpdateDeviceConfig(dev.ID, dev.Storage)
				}
			}
		}
	}()

	// 9. Wait for shutdown signal
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	<-sigChan

	zap.L().Info("Shutting down...")
	cm.Shutdown()
}
