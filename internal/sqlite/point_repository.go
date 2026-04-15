package sqlite

import (
	"context"
	"database/sql"
	"edge-gateway/internal/model"
	"fmt"
	"log"
	"strings"
	"time"
)

type PointRepository interface {
	GetByDeviceID(ctx context.Context, deviceID string) ([]model.Point, error)
	GetByChannelAndDevice(ctx context.Context, channelID, deviceID string) ([]model.Point, error)
	Create(ctx context.Context, point model.Point, deviceID, channelID string) error
	Update(ctx context.Context, point model.Point, deviceID, channelID string) error
	Delete(ctx context.Context, pointID, deviceID string) error
	DeleteBatch(ctx context.Context, pointIDs []string, deviceID string) error
	DeleteByDeviceID(ctx context.Context, deviceID string) error
}

type pointRepository struct {
	db *sql.DB
}

func NewPointRepository() (PointRepository, error) {
	manager, err := GetDBManager()
	if err != nil {
		return nil, err
	}
	return &pointRepository{db: manager.GetDB()}, nil
}

type pointRow struct {
	ID            string
	DeviceID      string
	ChannelID     string
	Name          string
	RegisterType  sql.NullString
	FunctionCode  sql.NullInt64
	Address       string
	DataType      string
	Scale         sql.NullFloat64
	Offset        sql.NullFloat64
	Format        sql.NullString
	WordOrder     sql.NullString
	ReadFormula   sql.NullString
	WriteFormula  sql.NullString
	Unit          sql.NullString
	ReadWrite     string
	GroupName     sql.NullString
	ReportMode    sql.NullString
	ThresholdHigh sql.NullFloat64
	ThresholdLow  sql.NullFloat64
}

func (r *pointRow) toModel() model.Point {
	point := model.Point{
		ID:        r.ID,
		Name:      r.Name,
		Address:   r.Address,
		DataType:  r.DataType,
		ReadWrite: r.ReadWrite,
		DeviceID:  r.DeviceID,
	}

	if r.RegisterType.Valid {
		point.RegisterType = model.ParseRegisterType(r.RegisterType.String)
	}

	if r.FunctionCode.Valid {
		point.FunctionCode = byte(r.FunctionCode.Int64)
	}

	if r.Scale.Valid {
		point.Scale = r.Scale.Float64
	} else {
		point.Scale = 1.0
	}

	if r.Offset.Valid {
		point.Offset = r.Offset.Float64
	}

	if r.Format.Valid {
		point.Format = r.Format.String
	}

	if r.WordOrder.Valid {
		point.WordOrder = r.WordOrder.String
	}

	if r.ReadFormula.Valid {
		point.ReadFormula = r.ReadFormula.String
	}

	if r.WriteFormula.Valid {
		point.WriteFormula = r.WriteFormula.String
	}

	if r.Unit.Valid {
		point.Unit = r.Unit.String
	}

	if r.GroupName.Valid {
		point.Group = r.GroupName.String
	}

	if r.ReportMode.Valid {
		point.ReportMode = r.ReportMode.String
	}

	if r.ThresholdHigh.Valid && r.ThresholdLow.Valid {
		point.Threshold = &model.ThresholdConfig{
			High: r.ThresholdHigh.Float64,
			Low:  r.ThresholdLow.Float64,
		}
	}

	return point
}

func modelToPointRow(point model.Point, deviceID, channelID string) *pointRow {
	row := &pointRow{
		ID:        point.ID,
		DeviceID:  deviceID,
		ChannelID: channelID,
		Name:      point.Name,
		Address:   point.Address,
		DataType:  point.DataType,
		ReadWrite: point.ReadWrite,
	}

	// RegisterType 总是保存，即使为零值也保存（默认为 Holding Registers）
	row.RegisterType = sql.NullString{String: point.RegisterType.String(), Valid: true}

	// FunctionCode 总是保存，0 也是有效值（表示使用标准功能码）
	row.FunctionCode = sql.NullInt64{Int64: int64(point.FunctionCode), Valid: true}

	if point.Scale != 1.0 {
		row.Scale = sql.NullFloat64{Float64: point.Scale, Valid: true}
	}

	if point.Offset != 0.0 {
		row.Offset = sql.NullFloat64{Float64: point.Offset, Valid: true}
	}

	if point.Format != "" {
		row.Format = sql.NullString{String: point.Format, Valid: true}
	}

	if point.WordOrder != "" {
		row.WordOrder = sql.NullString{String: point.WordOrder, Valid: true}
	}

	if point.ReadFormula != "" {
		row.ReadFormula = sql.NullString{String: point.ReadFormula, Valid: true}
	}

	if point.WriteFormula != "" {
		row.WriteFormula = sql.NullString{String: point.WriteFormula, Valid: true}
	}

	if point.Unit != "" {
		row.Unit = sql.NullString{String: point.Unit, Valid: true}
	}

	if point.Group != "" {
		row.GroupName = sql.NullString{String: point.Group, Valid: true}
	}

	if point.ReportMode != "" {
		row.ReportMode = sql.NullString{String: point.ReportMode, Valid: true}
	}

	if point.Threshold != nil {
		row.ThresholdHigh = sql.NullFloat64{Float64: point.Threshold.High, Valid: true}
		row.ThresholdLow = sql.NullFloat64{Float64: point.Threshold.Low, Valid: true}
	}

	return row
}

func (r *pointRepository) GetByDeviceID(ctx context.Context, deviceID string) ([]model.Point, error) {
	query := `SELECT id, device_id, channel_id, name, register_type, function_code, address, data_type, scale, offset, format, word_order, read_formula, write_formula, unit, readwrite, group_name, report_mode, threshold_high, threshold_low FROM points WHERE device_id=? ORDER BY id`

	rows, err := r.db.QueryContext(ctx, query, deviceID)
	if err != nil {
		return nil, fmt.Errorf("查询点位列表失败: %w", err)
	}
	defer rows.Close()

	var points []model.Point
	for rows.Next() {
		var row pointRow
		if err := rows.Scan(
			&row.ID, &row.DeviceID, &row.ChannelID, &row.Name,
			&row.RegisterType, &row.FunctionCode, &row.Address, &row.DataType,
			&row.Scale, &row.Offset, &row.Format, &row.WordOrder,
			&row.ReadFormula, &row.WriteFormula, &row.Unit, &row.ReadWrite,
			&row.GroupName, &row.ReportMode, &row.ThresholdHigh, &row.ThresholdLow,
		); err != nil {
			return nil, fmt.Errorf("扫描点位行失败: %w", err)
		}
		points = append(points, row.toModel())
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("遍历点位列表失败: %w", err)
	}

	return points, nil
}

func (r *pointRepository) GetByChannelAndDevice(ctx context.Context, channelID, deviceID string) ([]model.Point, error) {
	query := `SELECT id, device_id, channel_id, name, register_type, function_code, address, data_type, scale, offset, format, word_order, read_formula, write_formula, unit, readwrite, group_name, report_mode,threshold_high, threshold_low FROM points WHERE channel_id=? AND device_id=? ORDER BY id`
	ctx, cancel := context.WithTimeout(ctx, 2000*time.Millisecond)
	defer cancel() // 确保函数退出时释放资源
	rows, err := r.db.QueryContext(ctx, query, channelID, deviceID)
	if err != nil {
		return nil, fmt.Errorf("查询点位列表失败: %w", err)
	}
	defer func(rows *sql.Rows) {
		err := rows.Close()
		if err != nil {
			log.Printf("关闭行失败: %v", err)
		}
	}(rows)

	var points []model.Point
	for rows.Next() {
		var row pointRow
		if err := rows.Scan(
			&row.ID, &row.DeviceID, &row.ChannelID, &row.Name,
			&row.RegisterType, &row.FunctionCode, &row.Address, &row.DataType,
			&row.Scale, &row.Offset, &row.Format, &row.WordOrder,
			&row.ReadFormula, &row.WriteFormula, &row.Unit, &row.ReadWrite,
			&row.GroupName, &row.ReportMode, &row.ThresholdHigh, &row.ThresholdLow,
		); err != nil {
			return nil, fmt.Errorf("扫描点位行失败: %w", err)
		}
		points = append(points, row.toModel())
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("遍历点位列表失败: %w", err)
	}

	return points, nil
}

func (r *pointRepository) Create(ctx context.Context, point model.Point, deviceID, channelID string) error {
	row := modelToPointRow(point, deviceID, channelID)

	query := `INSERT INTO points (id, device_id, channel_id, name, register_type, function_code, address, data_type, scale, offset, format, word_order, read_formula, write_formula, unit, readwrite, group_name, report_mode, threshold_high, threshold_low) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

	_, err := r.db.ExecContext(ctx, query,
		row.ID, row.DeviceID, row.ChannelID, row.Name,
		row.RegisterType, row.FunctionCode, row.Address, row.DataType,
		row.Scale, row.Offset, row.Format, row.WordOrder,
		row.ReadFormula, row.WriteFormula, row.Unit, row.ReadWrite,
		row.GroupName, row.ReportMode, row.ThresholdHigh, row.ThresholdLow,
	)

	if err != nil {
		return fmt.Errorf("创建点位失败: %w", err)
	}

	return nil
}

func (r *pointRepository) Update(ctx context.Context, point model.Point, deviceID, channelID string) error {
	row := modelToPointRow(point, deviceID, channelID)

	query := `UPDATE points SET name=?, register_type=?, function_code=?, address=?, data_type=?, scale=?, offset=?, format=?, word_order=?, read_formula=?, write_formula=?, unit=?, readwrite=?, group_name=?, report_mode=?, threshold_high=?, threshold_low=? WHERE id=? AND device_id=? AND channel_id=?`

	result, err := r.db.ExecContext(ctx, query,
		row.Name, row.RegisterType, row.FunctionCode, row.Address, row.DataType,
		row.Scale, row.Offset, row.Format, row.WordOrder,
		row.ReadFormula, row.WriteFormula, row.Unit, row.ReadWrite,
		row.GroupName, row.ReportMode, row.ThresholdHigh, row.ThresholdLow,
		row.ID, row.DeviceID, row.ChannelID,
	)

	if err != nil {
		// 打印error信息
		log.Println("error:", err)
		return fmt.Errorf("更新点位失败: %w", err)
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		return fmt.Errorf("点位不存在: %s", point.ID)
	}

	return nil
}

func (r *pointRepository) Delete(ctx context.Context, pointID, deviceID string) error {
	query := `DELETE FROM points WHERE id=? AND device_id=?`

	result, err := r.db.ExecContext(ctx, query, pointID, deviceID)
	if err != nil {
		return fmt.Errorf("删除点位失败: %w", err)
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		return fmt.Errorf("点位不存在: %s", pointID)
	}

	return nil
}

func (r *pointRepository) DeleteByDeviceID(ctx context.Context, deviceID string) error {
	query := `DELETE FROM points WHERE device_id=?`

	_, err := r.db.ExecContext(ctx, query, deviceID)
	if err != nil {
		return fmt.Errorf("删除设备点位失败: %w", err)
	}

	return nil
}

func (r *pointRepository) DeleteBatch(ctx context.Context, pointIDs []string, deviceID string) error {
	if len(pointIDs) == 0 {
		return nil
	}

	// 构建 IN 查询
	placeholders := make([]string, len(pointIDs))
	args := make([]interface{}, len(pointIDs)+1)
	for i, id := range pointIDs {
		placeholders[i] = "?"
		args[i] = id
	}
	args[len(pointIDs)] = deviceID

	query := fmt.Sprintf("DELETE FROM points WHERE id IN (%s) AND device_id=?", strings.Join(placeholders, ","))

	result, err := r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("批量删除点位失败: %w", err)
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		return fmt.Errorf("没有找到要删除的点位")
	}

	return nil
}
