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

	query := `SELECT id, device_id, channel_id, name, address, data_type FROM points WHERE id LIKE '%101%' OR name LIKE '%101%' OR address='101' OR address LIKE '%101%'`
	rows, err := db.Query(query)
	if err != nil {
		log.Fatal(err)
	}
	defer rows.Close()

	fmt.Println("Found points matching '101':")
	fmt.Println("ID | Device ID | Channel ID | Name | Address | Data Type")
	fmt.Println("---|-----------|------------|------|---------|----------")

	count := 0
	for rows.Next() {
		var id, deviceID, channelID, name, address, dataType string
		if err := rows.Scan(&id, &deviceID, &channelID, &name, &address, &dataType); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("%s | %s | %s | %s | %s | %s\n", id, deviceID, channelID, name, address, dataType)
		count++
	}

	if count == 0 {
		fmt.Println("No points found with '101' in ID, name, or address")
	} else {
		fmt.Printf("\nTotal: %d points\n", count)
	}

	if err := rows.Err(); err != nil {
		log.Fatal(err)
	}
}
