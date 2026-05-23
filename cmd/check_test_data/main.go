package main

import (
	"database/sql"
	"fmt"
	"log"

	_ "github.com/mattn/go-sqlite3"
)

func main() {
	db, err := sql.Open("sqlite3", "data/edgex_channel.db")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	// 检查通道数量
	var channelCount int
	err = db.QueryRow("SELECT COUNT(*) FROM channels WHERE id LIKE 'TEST_NEC%'").Scan(&channelCount)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("测试通道数量: %d\n", channelCount)

	// 检查设备数量
	var deviceCount int
	err = db.QueryRow("SELECT COUNT(*) FROM devices WHERE channel_id LIKE 'TEST_NEC%'").Scan(&deviceCount)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("测试设备数量: %d\n", deviceCount)

	// 检查测点数量
	var pointCount int
	err = db.QueryRow("SELECT COUNT(*) FROM points WHERE channel_id LIKE 'TEST_NEC%'").Scan(&pointCount)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("测试测点数量: %d\n", pointCount)

	// 列出通道
	rows, err := db.Query("SELECT id, name FROM channels WHERE id LIKE 'TEST_NEC%'")
	if err != nil {
		log.Fatal(err)
	}
	defer rows.Close()

	fmt.Println("\n通道列表:")
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("  - %s (%s)\n", id, name)
	}

	// 列出设备
	rows2, err := db.Query("SELECT id, name, channel_id FROM devices WHERE channel_id LIKE 'TEST_NEC%' LIMIT 5")
	if err != nil {
		log.Fatal(err)
	}
	defer rows2.Close()

	fmt.Println("\n设备列表 (前5个):")
	for rows2.Next() {
		var id, name, channelID string
		if err := rows2.Scan(&id, &name, &channelID); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("  - %s (%s) [通道: %s]\n", id, name, channelID)
	}
}
