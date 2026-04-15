package sqlite

import (
	"context"
	"database/sql"
	"edge-gateway/internal/model"
	"encoding/json"
	"fmt"
	"time"
)

// NorthboundOPCUARepository OPC UA配置仓储接口
type NorthboundOPCUARepository interface {
	GetAll(ctx context.Context) ([]model.OPCUAConfig, error)
	GetByID(ctx context.Context, id string) (*model.OPCUAConfig, error)
	Create(ctx context.Context, config model.OPCUAConfig) error
	Update(ctx context.Context, config model.OPCUAConfig) error
	Delete(ctx context.Context, id string) error
}

type northboundOPCUARepository struct {
	db *sql.DB
}

func NewNorthboundOPCUARepository() (NorthboundOPCUARepository, error) {
	manager, err := GetDBManager()
	if err != nil {
		return nil, err
	}
	return &northboundOPCUARepository{db: manager.GetDB()}, nil
}

// opcuaRow 数据库行结构
type opcuaRow struct {
	ID              string
	Name            string
	Enable          bool
	Port            int
	Endpoint        sql.NullString
	SecurityPolicy  sql.NullString
	SecurityMode    sql.NullString
	TrustedCertPath sql.NullString
	AuthMethods     sql.NullString
	UsersConfig     sql.NullString
	CertFile        sql.NullString
	KeyFile         sql.NullString
	DevicesConfig   sql.NullString
	CreateTime      string
	UpdateTime      string
}

// toModel 转换为模型
func (r *opcuaRow) toModel() model.OPCUAConfig {
	config := model.OPCUAConfig{
		ID:     r.ID,
		Name:   r.Name,
		Enable: r.Enable,
		Port:   r.Port,
	}

	// 解析可选字段
	if r.Endpoint.Valid {
		config.Endpoint = r.Endpoint.String
	}
	if r.SecurityPolicy.Valid {
		config.SecurityPolicy = r.SecurityPolicy.String
	} else {
		config.SecurityPolicy = "None"
	}
	if r.SecurityMode.Valid {
		config.SecurityMode = r.SecurityMode.String
	} else {
		config.SecurityMode = "None"
	}
	if r.TrustedCertPath.Valid {
		config.TrustedCertPath = r.TrustedCertPath.String
	}
	if r.AuthMethods.Valid && r.AuthMethods.String != "" {
		json.Unmarshal([]byte(r.AuthMethods.String), &config.AuthMethods)
	}
	if r.UsersConfig.Valid && r.UsersConfig.String != "" {
		json.Unmarshal([]byte(r.UsersConfig.String), &config.Users)
	}
	if r.CertFile.Valid {
		config.CertFile = r.CertFile.String
	}
	if r.KeyFile.Valid {
		config.KeyFile = r.KeyFile.String
	}

	// 解析设备配置 JSON
	if r.DevicesConfig.Valid && r.DevicesConfig.String != "" {
		json.Unmarshal([]byte(r.DevicesConfig.String), &config.Devices)
	}

	return config
}

// modelToRow 模型转换为数据库行
func modelToOPCUARow(config model.OPCUAConfig) *opcuaRow {
	row := &opcuaRow{
		ID:         config.ID,
		Name:       config.Name,
		Enable:     config.Enable,
		Port:       config.Port,
		CreateTime: time.Now().Format("2006-01-02 15:04:05"),
		UpdateTime: time.Now().Format("2006-01-02 15:04:05"),
	}

	// 设置可选字段
	if config.Endpoint != "" {
		row.Endpoint = sql.NullString{String: config.Endpoint, Valid: true}
	}
	if config.SecurityPolicy != "" {
		row.SecurityPolicy = sql.NullString{String: config.SecurityPolicy, Valid: true}
	}
	if config.SecurityMode != "" {
		row.SecurityMode = sql.NullString{String: config.SecurityMode, Valid: true}
	}
	if config.TrustedCertPath != "" {
		row.TrustedCertPath = sql.NullString{String: config.TrustedCertPath, Valid: true}
	}
	if len(config.AuthMethods) > 0 {
		authJSON, _ := json.Marshal(config.AuthMethods)
		row.AuthMethods = sql.NullString{String: string(authJSON), Valid: true}
	}
	if len(config.Users) > 0 {
		usersJSON, _ := json.Marshal(config.Users)
		row.UsersConfig = sql.NullString{String: string(usersJSON), Valid: true}
	}
	if config.CertFile != "" {
		row.CertFile = sql.NullString{String: config.CertFile, Valid: true}
	}
	if config.KeyFile != "" {
		row.KeyFile = sql.NullString{String: config.KeyFile, Valid: true}
	}

	// 序列化设备配置 JSON
	if len(config.Devices) > 0 {
		devicesJSON, _ := json.Marshal(config.Devices)
		row.DevicesConfig = sql.NullString{String: string(devicesJSON), Valid: true}
	}

	return row
}

func (r *northboundOPCUARepository) GetAll(ctx context.Context) ([]model.OPCUAConfig, error) {
	query := `SELECT id, name, enable, port, endpoint, security_policy, security_mode,
		trusted_cert_path, auth_methods, users_config, cert_file, key_file,
		devices_config, create_time, update_time 
		FROM northbound_opcua ORDER BY id`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("查询OPC UA配置列表失败: %w", err)
	}
	defer rows.Close()

	var configs []model.OPCUAConfig
	for rows.Next() {
		var row opcuaRow
		if err := rows.Scan(
			&row.ID, &row.Name, &row.Enable, &row.Port, &row.Endpoint,
			&row.SecurityPolicy, &row.SecurityMode, &row.TrustedCertPath,
			&row.AuthMethods, &row.UsersConfig, &row.CertFile, &row.KeyFile,
			&row.DevicesConfig, &row.CreateTime, &row.UpdateTime,
		); err != nil {
			return nil, fmt.Errorf("扫描OPC UA配置行失败: %w", err)
		}
		configs = append(configs, row.toModel())
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("遍历OPC UA配置列表失败: %w", err)
	}

	return configs, nil
}

func (r *northboundOPCUARepository) GetByID(ctx context.Context, id string) (*model.OPCUAConfig, error) {
	query := `SELECT id, name, enable, port, endpoint, security_policy, security_mode,
		trusted_cert_path, auth_methods, users_config, cert_file, key_file,
		devices_config, create_time, update_time 
		FROM northbound_opcua WHERE id = ?`

	var row opcuaRow
	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&row.ID, &row.Name, &row.Enable, &row.Port, &row.Endpoint,
		&row.SecurityPolicy, &row.SecurityMode, &row.TrustedCertPath,
		&row.AuthMethods, &row.UsersConfig, &row.CertFile, &row.KeyFile,
		&row.DevicesConfig, &row.CreateTime, &row.UpdateTime,
	)

	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("OPC UA配置不存在: %s", id)
	}
	if err != nil {
		return nil, fmt.Errorf("查询OPC UA配置失败: %w", err)
	}

	config := row.toModel()
	return &config, nil
}

func (r *northboundOPCUARepository) Create(ctx context.Context, config model.OPCUAConfig) error {
	row := modelToOPCUARow(config)

	query := `INSERT INTO northbound_opcua (
		id, name, enable, port, endpoint, security_policy, security_mode,
		trusted_cert_path, auth_methods, users_config, cert_file, key_file,
		devices_config, create_time, update_time
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

	_, err := r.db.ExecContext(ctx, query,
		row.ID, row.Name, row.Enable, row.Port, row.Endpoint,
		row.SecurityPolicy, row.SecurityMode, row.TrustedCertPath,
		row.AuthMethods, row.UsersConfig, row.CertFile, row.KeyFile,
		row.DevicesConfig, row.CreateTime, row.UpdateTime,
	)

	if err != nil {
		return fmt.Errorf("创建OPC UA配置失败: %w", err)
	}

	return nil
}

func (r *northboundOPCUARepository) Update(ctx context.Context, config model.OPCUAConfig) error {
	row := modelToOPCUARow(config)
	row.UpdateTime = time.Now().Format("2006-01-02 15:04:05")

	query := `UPDATE northbound_opcua SET 
		name=?, enable=?, port=?, endpoint=?, security_policy=?, security_mode=?,
		trusted_cert_path=?, auth_methods=?, users_config=?, cert_file=?, key_file=?,
		devices_config=?, update_time=?
		WHERE id=?`

	result, err := r.db.ExecContext(ctx, query,
		row.Name, row.Enable, row.Port, row.Endpoint, row.SecurityPolicy,
		row.SecurityMode, row.TrustedCertPath, row.AuthMethods, row.UsersConfig,
		row.CertFile, row.KeyFile, row.DevicesConfig, row.UpdateTime, row.ID,
	)

	if err != nil {
		return fmt.Errorf("更新OPC UA配置失败: %w", err)
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		return fmt.Errorf("OPC UA配置不存在: %s", config.ID)
	}

	return nil
}

func (r *northboundOPCUARepository) Delete(ctx context.Context, id string) error {
	query := `DELETE FROM northbound_opcua WHERE id = ?`

	result, err := r.db.ExecContext(ctx, query, id)
	if err != nil {
		return fmt.Errorf("删除OPC UA配置失败: %w", err)
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		return fmt.Errorf("OPC UA配置不存在: %s", id)
	}

	return nil
}
