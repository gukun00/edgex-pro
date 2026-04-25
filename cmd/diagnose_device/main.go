package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

func main() {
	// 打开数据库
	db, err := sql.Open("sqlite3", "./data/gateway.db")
	if err != nil {
		log.Fatalf("Failed to open database: %v", err)
	}
	defer db.Close()

	// 查询设备信息
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	query := `
		SELECT 
			d.id, d.name, d.channel_id, d.enable, d.state,
			d.fail_count, d.success_count, d.last_fail_time, d.next_retry_time,
			d.last_collect_time, d.interval,
			ch.name as channel_name, ch.protocol
		FROM devices d
		LEFT JOIN channels ch ON d.channel_id = ch.id
		WHERE d.name LIKE '%温度传感器%' OR d.state >= 2
		ORDER BY d.state DESC, d.fail_count DESC
	`

	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		log.Fatalf("Query failed: %v", err)
	}
	defer rows.Close()

	fmt.Println(strings.Repeat("=", 120))
	fmt.Printf("%-20s | %-25s | %-20s | %-6s | %-6s | %-12s | %-12s | %-25s\n",
		"设备ID", "设备名称", "通道", "启用", "状态", "失败次数", "成功次数", "下次重试时间")
	fmt.Println(strings.Repeat("=", 120))

	count := 0
	for rows.Next() {
		var (
			id, name, channelID, channelName, protocol string
			enable                                     bool
			state, failCount, successCount, interval   int
			lastFailTime, nextRetryTime, lastCollect   sql.NullString
		)

		err := rows.Scan(
			&id, &name, &channelID, &enable, &state,
			&failCount, &successCount, &lastFailTime, &nextRetryTime,
			&lastCollect, &interval, &channelName, &protocol,
		)
		if err != nil {
			log.Printf("Scan error: %v", err)
			continue
		}

		stateStr := getStateString(state)
		_ = stateStr // 用于后续扩展
		nextRetry := "-"
		if nextRetryTime.Valid {
			nextRetry = nextRetryTime.String
		}

		fmt.Printf("%-20s | %-25s | %-20s | %-6t | %-6d | %-12d | %-12d | %-25s\n",
			id, name, channelName, enable, state, failCount, successCount, nextRetry)
		count++
	}

	fmt.Println(strings.Repeat("=", 120))
	fmt.Printf("共找到 %d 个设备\n\n", count)

	// 显示详细的设备状态说明
	fmt.Println("设备状态说明:")
	fmt.Println("  0 - Online (在线): 正常采集")
	fmt.Println("  1 - Unstable (不稳定): 连续失败3-9次，5秒后重试")
	fmt.Println("  2 - Offline (离线): 未使用")
	fmt.Println("  3 - Quarantine (隔离): 连续失败≥10次，指数退避（最长5分钟）")
	fmt.Println()

	// 查询点位信息
	fmt.Println("\n查询'温度传感器 1'的点位信息...")
	pointQuery := `
		SELECT p.id, p.name, p.address, p.data_type, p.readwrite
		FROM points p
		JOIN devices d ON p.device_id = d.id
		WHERE d.name = '温度传感器 1'
	`

	pointRows, err := db.QueryContext(ctx, pointQuery)
	if err != nil {
		log.Printf("Query points failed: %v", err)
		return
	}
	defer pointRows.Close()

	fmt.Printf("%-20s | %-25s | %-15s | %-12s | %-10s\n", "点位ID", "点位名称", "地址", "数据类型", "读写")
	fmt.Println(strings.Repeat("-", 85))

	pointCount := 0
	for pointRows.Next() {
		var id, name, address, dataType, readWrite string
		err := pointRows.Scan(&id, &name, &address, &dataType, &readWrite)
		if err != nil {
			log.Printf("Scan point error: %v", err)
			continue
		}
		fmt.Printf("%-20s | %-25s | %-15s | %-12s | %-10s\n", id, name, address, dataType, readWrite)
		pointCount++
	}

	if pointCount == 0 {
		fmt.Println("未找到点位信息")
	} else {
		fmt.Printf("\n共 %d 个点位\n", pointCount)
	}

	// 查询最近的采集指标
	fmt.Println("\n\n查询设备采集指标...")
	metricsQuery := `
		SELECT device_id, point_success_rate, abnormal_points, consecutive_failures,
			   last_collect_time, avg_rtt_us, health_score, total_reads, failed_reads
		FROM device_metrics
		WHERE device_id IN (
			SELECT id FROM devices WHERE name LIKE '%温度传感器%'
		)
		ORDER BY last_collect_time DESC
		LIMIT 5
	`

	metricsRows, err := db.QueryContext(ctx, metricsQuery)
	if err != nil {
		log.Printf("Query metrics failed: %v", err)
		return
	}
	defer metricsRows.Close()

	fmt.Printf("%-20s | %-18s | %-15s | %-20s | %-12s | %-12s | %-12s\n",
		"设备ID", "成功率", "异常点数", "最后采集时间", "平均RTT(us)", "健康评分", "总读取/失败")
	fmt.Println(strings.Repeat("-", 120))

	for metricsRows.Next() {
		var (
			deviceID            string
			successRate         float64
			abnormalPoints      int
			lastCollect         sql.NullString
			avgRTT              sql.NullInt64
			healthScore         sql.NullInt64
			totalReads          sql.NullInt64
			failedReads         sql.NullInt64
			consecutiveFailures int
		)

		err := metricsRows.Scan(
			&deviceID, &successRate, &abnormalPoints, &consecutiveFailures,
			&lastCollect, &avgRTT, &healthScore, &totalReads, &failedReads,
		)
		if err != nil {
			log.Printf("Scan metrics error: %v", err)
			continue
		}

		lc := "-"
		if lastCollect.Valid {
			lc = lastCollect.String
		}
		rtt := "-"
		if avgRTT.Valid {
			rtt = fmt.Sprintf("%d", avgRTT.Int64)
		}
		hs := "-"
		if healthScore.Valid {
			hs = fmt.Sprintf("%d", healthScore.Int64)
		}
		tr := "-"
		fr := "-"
		if totalReads.Valid {
			tr = fmt.Sprintf("%d", totalReads.Int64)
		}
		if failedReads.Valid {
			fr = fmt.Sprintf("%d", failedReads.Int64)
		}

		fmt.Printf("%-20s | %-17.1f%% | %-15d | %-20s | %-12s | %-12s | %s/%s\n",
			deviceID, successRate*100, abnormalPoints, lc, rtt, hs, tr, fr)
	}
}

func getStateString(state int) string {
	switch state {
	case 0:
		return "Online"
	case 1:
		return "Unstable"
	case 2:
		return "Offline"
	case 3:
		return "Quarantine"
	default:
		return fmt.Sprintf("Unknown(%d)", state)
	}
}
