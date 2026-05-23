package main

import (
	"context"
	"edge-gateway/internal/config"
	"edge-gateway/internal/core/edge"
	"edge-gateway/internal/core/managers"
	"edge-gateway/internal/core/pipeline"
	"edge-gateway/internal/core/shadow"
	_ "edge-gateway/internal/driver/bacnet"
	_ "edge-gateway/internal/driver/dlt645"
	_ "edge-gateway/internal/driver/ethernetip"
	_ "edge-gateway/internal/driver/iec104"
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
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.uber.org/zap"
)

func main() {
	// Parse command line flags
	confDir := flag.String("conf", "conf", "Configuration directory")
	// 默认关闭 WAL 模式，如果参数传入 -disable-wal 参数，则根据命令行参数决定
	disableWAL := flag.Bool("disable-wal", true, "Disable ShadowCore WAL persistence (use pure memory mode)")
	flag.Parse()

	// Load configuration from files
	cfgManager, err := config.NewConfigManager(*confDir)
	if err != nil {
		zap.L().Fatal("Failed to load configuration", zap.Error(err))
	}
	cfg := cfgManager.GetConfig()

	// Create LogBroadcaster
	logBroadcaster := logger.NewLogBroadcaster()

	// Init Logger (Console only for startup)
	logger.InitLogger(cfg.Server.LogLevel, "", nil)
	zap.L().Info("Starting Industrial Edge Gateway...", zap.String("log_level", cfg.Server.LogLevel))

	// Re-init Logger with config and broadcaster
	// Ensure logs directory exists
	if err := os.MkdirAll("logs", 0755); err != nil {
		zap.L().Warn("Failed to create logs directory", zap.Error(err))
	}
	logger.InitLogger(cfg.Server.LogLevel, "logs/gateway.log", logBroadcaster)
	zap.L().Info("Logger initialized", zap.String("level", cfg.Server.LogLevel), zap.String("file", "logs/gateway.log"))

	// 2. Init Storage (使用默认路径)
	store, err := storage.NewStorage("data/gateway.db")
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
	pl := pipeline.NewDataPipeline(100)

	// Set storage for automatic persistence
	if store != nil {
		pl.SetStorage(store)
	}

	// Init Shadow Core and Shadow Ingress for real-time device state caching
	var shadowIngress *shadow.ShadowIngress
	if store != nil {
		// ✅ 根据命令行参数决定是否启用 WAL
		sc := shadow.NewShadowCoreWithConfig(store, !*disableWAL)
		// Set as global instance for API access (e.g., metrics_handler.go)
		shadow.SetGlobalShadowCore(sc)
		sc.Start()
		defer sc.Stop()

		if *disableWAL {
			zap.L().Info("ShadowCore initialized in PURE MEMORY mode (WAL disabled) - Startup is instant!")
		} else {
			zap.L().Info("ShadowCore initialized successfully with WAL persistence")
		}

		// Create ShadowIngress with buffer size 100 and flush interval 500ms
		shadowIngress = shadow.NewShadowIngress(sc, 100, 500*time.Millisecond)
		shadowIngress.Start()
		defer shadowIngress.Stop()
		zap.L().Info("ShadowIngress initialized successfully")

		// Connect ShadowIngress to Pipeline
		pl.SetShadowIngress(shadowIngress)
		zap.L().Info("Pipeline connected to ShadowIngress")
	}

	// Init Edge Compute Engine
	ecm := edge.NewEngine(pl, store, func(rules []model.EdgeRule) error {
		// 规则已保存到数据库，此回调仅用于日志记录
		zap.L().Info("Edge rules updated", zap.Int("count", len(rules)))
		return nil
	})
	// 从数据库加载规则并启动引擎
	ecm.Start()

	// 4. Init Channel Manager (Before Northbound)
	cm := managers.NewChannelManager(pl)

	// 5. Init Northbound Manager
	nbm := managers.NewNorthboundManager(model.NorthboundConfig{}, pl, cm, store)
	nbm.SetChannelManager(cm)
	cm.SetStatusHandler(func(deviceID string, status int) {
		nbm.OnDeviceStatusChange(deviceID, status)
	})

	// 从数据库加载北向配置
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := nbm.LoadConfigFromDB(ctx); err != nil {
		zap.L().Warn("从数据库加载北向配置失败", zap.Error(err))
	} else {
		zap.L().Info("从数据库加载北向配置成功")
	}

	// Connect Edge Compute to Northbound
	ecm.SetNorthboundManager(nbm)

	// Init System Manager
	sm := managers.NewSystemManager(cfg, *confDir)

	// Init Device Storage Manager
	dsm := managers.NewDeviceStorageManager(store, pl)

	// 4. Init Web Server
	srv := server.NewServer(cm, store, pl, nbm, ecm, sm, dsm, logBroadcaster)

	// Register pipeline handler for WebSocket broadcast
	pl.AddHandler(func(v model.Value) {
		srv.BroadcastValue(v)
	})

	pl.Start()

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
			zap.L().Warn("从数据库加载通道失败", zap.Error(dbErr))
		}
	} else {
		zap.L().Warn("创建 ChannelService 失败。", zap.Error(err))
	}

	// 启动所有通道
	for _, ch := range channelsToStart {
		// 从数据库加载的通道已经包含完整数据，直接启动采集即可
		// AddChannel() 用于运行时动态添加通道（会重复持久化），这里不需要

		// 只有启用的通道才启动采集
		if !ch.Enable {
			zap.L().Info("通道已禁用，已加载但不启动。请在 UI 中启用该通道以开始采集",
				zap.String("channel", ch.Name),
				zap.String("channel_id", ch.ID))
			continue
		}

		// 启动通道采集（内部会自动处理驱动初始化和设备注册）
		err := cm.StartChannel(ch.ID)
		if err != nil {
			zap.L().Error("Failed to start channel", zap.String("channel", ch.Name), zap.Error(err))
		}
	}

	// Start Northbound Manager (after channels are loaded so OPC UA can build address space)
	nbm.Start()
	defer nbm.Stop()

	// 6. Start Web Server
	go func() {
		addr := fmt.Sprintf(":%d", cfg.Server.Port) // 从 server.yaml 读取端口
		zap.L().Info("Web server starting", zap.String("addr", addr), zap.Int("port", cfg.Server.Port))
		if err := srv.Start(addr); err != nil {
			zap.L().Fatal("Web server failed", zap.Error(err))
		}
	}()

	// 7. Wait for shutdown signal
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	<-sigChan

	zap.L().Info("Shutting down...")
	cm.Shutdown()
}
