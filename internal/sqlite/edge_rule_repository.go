package sqlite

import (
	"context"
	"database/sql"
	"edge-gateway/internal/model"
	"encoding/json"
	"fmt"

	_ "github.com/mattn/go-sqlite3"
)

// EdgeRuleRepository provides database operations for edge rules
type EdgeRuleRepository struct {
	db *sql.DB
}

// NewEdgeRuleRepository creates a new EdgeRuleRepository
func NewEdgeRuleRepository() (*EdgeRuleRepository, error) {
	manager, err := GetDBManager()
	if err != nil {
		return nil, fmt.Errorf("failed to get database manager: %w", err)
	}

	return &EdgeRuleRepository{db: manager.GetDB()}, nil
}

// CreateRule inserts a new edge rule into the database
func (r *EdgeRuleRepository) CreateRule(ctx context.Context, rule model.EdgeRule) error {
	sourcesJSON, err := json.Marshal(rule.Sources)
	if err != nil {
		return fmt.Errorf("failed to marshal sources: %w", err)
	}

	actionsJSON, err := json.Marshal(rule.Actions)
	if err != nil {
		return fmt.Errorf("failed to marshal actions: %w", err)
	}

	var windowConfigJSON, stateConfigJSON []byte
	if rule.Window != nil {
		windowConfigJSON, err = json.Marshal(rule.Window)
		if err != nil {
			return fmt.Errorf("failed to marshal window config: %w", err)
		}
	}

	if rule.State != nil {
		stateConfigJSON, err = json.Marshal(rule.State)
		if err != nil {
			return fmt.Errorf("failed to marshal state config: %w", err)
		}
	}

	query := `
		INSERT INTO edge_rules (
			id, name, type, enable, priority, check_interval, trigger_mode,
			sources, trigger_logic, condition, expression, actions,
			window_config, state_config, create_time, update_time
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, datetime('now'), datetime('now'))
	`

	_, err = r.db.ExecContext(ctx, query,
		rule.ID,
		rule.Name,
		rule.Type,
		rule.Enable,
		rule.Priority,
		rule.CheckInterval,
		rule.TriggerMode,
		string(sourcesJSON),
		rule.TriggerLogic,
		rule.Condition,
		rule.Expression,
		string(actionsJSON),
		string(windowConfigJSON),
		string(stateConfigJSON),
	)

	if err != nil {
		return fmt.Errorf("failed to insert edge rule: %w", err)
	}

	return nil
}

// UpdateRule updates an existing edge rule in the database
func (r *EdgeRuleRepository) UpdateRule(ctx context.Context, rule model.EdgeRule) error {
	sourcesJSON, err := json.Marshal(rule.Sources)
	if err != nil {
		return fmt.Errorf("failed to marshal sources: %w", err)
	}

	actionsJSON, err := json.Marshal(rule.Actions)
	if err != nil {
		return fmt.Errorf("failed to marshal actions: %w", err)
	}

	var windowConfigJSON, stateConfigJSON []byte
	if rule.Window != nil {
		windowConfigJSON, err = json.Marshal(rule.Window)
		if err != nil {
			return fmt.Errorf("failed to marshal window config: %w", err)
		}
	}

	if rule.State != nil {
		stateConfigJSON, err = json.Marshal(rule.State)
		if err != nil {
			return fmt.Errorf("failed to marshal state config: %w", err)
		}
	}

	query := `
		UPDATE edge_rules SET
			name = ?, type = ?, enable = ?, priority = ?, check_interval = ?,
			trigger_mode = ?, sources = ?, trigger_logic = ?, condition = ?,
			expression = ?, actions = ?, window_config = ?, state_config = ?,
			update_time = datetime('now')
		WHERE id = ?
	`

	result, err := r.db.ExecContext(ctx, query,
		rule.Name,
		rule.Type,
		rule.Enable,
		rule.Priority,
		rule.CheckInterval,
		rule.TriggerMode,
		string(sourcesJSON),
		rule.TriggerLogic,
		rule.Condition,
		rule.Expression,
		string(actionsJSON),
		string(windowConfigJSON),
		string(stateConfigJSON),
		rule.ID,
	)

	if err != nil {
		return fmt.Errorf("failed to update edge rule: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get rows affected: %w", err)
	}

	if rowsAffected == 0 {
		return fmt.Errorf("rule not found: %s", rule.ID)
	}

	return nil
}

// DeleteRule deletes an edge rule from the database
func (r *EdgeRuleRepository) DeleteRule(ctx context.Context, id string) error {
	query := `DELETE FROM edge_rules WHERE id = ?`

	result, err := r.db.ExecContext(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to delete edge rule: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get rows affected: %w", err)
	}

	if rowsAffected == 0 {
		return fmt.Errorf("rule not found: %s", id)
	}

	return nil
}

// GetRule retrieves a single edge rule by ID
func (r *EdgeRuleRepository) GetRule(ctx context.Context, id string) (*model.EdgeRule, error) {
	query := `
		SELECT id, name, type, enable, priority, check_interval, trigger_mode,
			   sources, trigger_logic, condition, expression, actions,
			   window_config, state_config, create_time, update_time
		FROM edge_rules
		WHERE id = ?
	`

	row := r.db.QueryRowContext(ctx, query, id)

	rule, err := r.scanRule(row)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("rule not found: %s", id)
		}
		return nil, err
	}

	return rule, nil
}

// GetAllRules retrieves all edge rules from the database
func (r *EdgeRuleRepository) GetAllRules(ctx context.Context) ([]model.EdgeRule, error) {
	query := `
		SELECT id, name, type, enable, priority, check_interval, trigger_mode,
			   sources, trigger_logic, condition, expression, actions,
			   window_config, state_config, create_time, update_time
		FROM edge_rules
		ORDER BY priority DESC, create_time ASC
	`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query edge rules: %w", err)
	}
	defer rows.Close()

	var rules []model.EdgeRule
	for rows.Next() {
		rule, err := r.scanRule(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan rule: %w", err)
		}
		rules = append(rules, *rule)
	}

	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating rules: %w", err)
	}

	return rules, nil
}

// GetEnabledRules retrieves only enabled edge rules
func (r *EdgeRuleRepository) GetEnabledRules(ctx context.Context) ([]model.EdgeRule, error) {
	query := `
		SELECT id, name, type, enable, priority, check_interval, trigger_mode,
			   sources, trigger_logic, condition, expression, actions,
			   window_config, state_config, create_time, update_time
		FROM edge_rules
		WHERE enable = 1
		ORDER BY priority DESC, create_time ASC
	`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query enabled edge rules: %w", err)
	}
	defer rows.Close()

	var rules []model.EdgeRule
	for rows.Next() {
		rule, err := r.scanRule(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan rule: %w", err)
		}
		rules = append(rules, *rule)
	}

	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating rules: %w", err)
	}

	return rules, nil
}

// scanRule scans a row into an EdgeRule struct
func (r *EdgeRuleRepository) scanRule(scanner interface {
	Scan(dest ...interface{}) error
}) (*model.EdgeRule, error) {
	var (
		id, name, ruleType, checkInterval, triggerMode string
		priority                                       int
		enable                                         bool
		triggerLogic, condition, expression            string
		sourcesJSON, actionsJSON                       string
		windowConfigJSON, stateConfigJSON              sql.NullString
		createTime, updateTime                         string
	)

	err := scanner.Scan(
		&id, &name, &ruleType, &enable, &priority, &checkInterval, &triggerMode,
		&sourcesJSON, &triggerLogic, &condition, &expression, &actionsJSON,
		&windowConfigJSON, &stateConfigJSON, &createTime, &updateTime,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to scan rule: %w", err)
	}

	rule := &model.EdgeRule{
		ID:            id,
		Name:          name,
		Type:          ruleType,
		Enable:        enable,
		Priority:      priority,
		CheckInterval: checkInterval,
		TriggerMode:   triggerMode,
		TriggerLogic:  triggerLogic,
		Condition:     condition,
		Expression:    expression,
	}

	// Parse sources
	if sourcesJSON != "" {
		if err := json.Unmarshal([]byte(sourcesJSON), &rule.Sources); err != nil {
			return nil, fmt.Errorf("failed to unmarshal sources: %w", err)
		}
	}

	// Parse actions
	if actionsJSON != "" {
		if err := json.Unmarshal([]byte(actionsJSON), &rule.Actions); err != nil {
			return nil, fmt.Errorf("failed to unmarshal actions: %w", err)
		}
	}

	// Parse window config
	if windowConfigJSON.Valid && windowConfigJSON.String != "" {
		var window model.WindowConfig
		if err := json.Unmarshal([]byte(windowConfigJSON.String), &window); err != nil {
			return nil, fmt.Errorf("failed to unmarshal window config: %w", err)
		}
		rule.Window = &window
	}

	// Parse state config
	if stateConfigJSON.Valid && stateConfigJSON.String != "" {
		var state model.StateConfig
		if err := json.Unmarshal([]byte(stateConfigJSON.String), &state); err != nil {
			return nil, fmt.Errorf("failed to unmarshal state config: %w", err)
		}
		rule.State = &state
	}

	return rule, nil
}

// CountRules returns the total number of edge rules
func (r *EdgeRuleRepository) CountRules(ctx context.Context) (int, error) {
	query := `SELECT COUNT(*) FROM edge_rules`

	var count int
	err := r.db.QueryRowContext(ctx, query).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("failed to count rules: %w", err)
	}

	return count, nil
}

// UpdateRuleEnable toggles the enable status of a rule
func (r *EdgeRuleRepository) UpdateRuleEnable(ctx context.Context, id string, enable bool) error {
	query := `UPDATE edge_rules SET enable = ?, update_time = datetime('now') WHERE id = ?`

	result, err := r.db.ExecContext(ctx, query, enable, id)
	if err != nil {
		return fmt.Errorf("failed to update rule enable status: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get rows affected: %w", err)
	}

	if rowsAffected == 0 {
		return fmt.Errorf("rule not found: %s", id)
	}

	return nil
}

// GetRulesByType retrieves rules filtered by type
func (r *EdgeRuleRepository) GetRulesByType(ctx context.Context, ruleType string) ([]model.EdgeRule, error) {
	query := `
		SELECT id, name, type, enable, priority, check_interval, trigger_mode,
			   sources, trigger_logic, condition, expression, actions,
			   window_config, state_config, create_time, update_time
		FROM edge_rules
		WHERE type = ?
		ORDER BY priority DESC, create_time ASC
	`

	rows, err := r.db.QueryContext(ctx, query, ruleType)
	if err != nil {
		return nil, fmt.Errorf("failed to query rules by type: %w", err)
	}
	defer rows.Close()

	var rules []model.EdgeRule
	for rows.Next() {
		rule, err := r.scanRule(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan rule: %w", err)
		}
		rules = append(rules, *rule)
	}

	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating rules: %w", err)
	}

	return rules, nil
}

// UpsertRule inserts or updates a rule (based on ID existence)
func (r *EdgeRuleRepository) UpsertRule(ctx context.Context, rule model.EdgeRule) error {
	// Check if rule exists
	existingRule, err := r.GetRule(ctx, rule.ID)
	if err != nil && err.Error() != fmt.Sprintf("rule not found: %s", rule.ID) {
		return err
	}

	if existingRule != nil {
		// Update existing rule
		return r.UpdateRule(ctx, rule)
	}

	// Insert new rule
	return r.CreateRule(ctx, rule)
}

// DeleteAllRules deletes all edge rules (use with caution!)
func (r *EdgeRuleRepository) DeleteAllRules(ctx context.Context) error {
	query := `DELETE FROM edge_rules`

	_, err := r.db.ExecContext(ctx, query)
	if err != nil {
		return fmt.Errorf("failed to delete all rules: %w", err)
	}

	return nil
}
