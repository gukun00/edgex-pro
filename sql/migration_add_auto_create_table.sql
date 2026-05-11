-- ============================================
-- 数据库迁移脚本：为 northbound_tdengine 表添加 auto_create_table 字段
-- 创建时间: 2026-05-11
-- 说明: 支持 TDengine 子表自动创建功能
-- ============================================

-- 检查字段是否已存在，如果不存在则添加
-- SQLite 不支持直接检查列是否存在，所以我们使用 ALTER TABLE
-- 如果字段已存在，这个语句会失败，但可以安全地忽略错误

ALTER TABLE northbound_tdengine ADD COLUMN auto_create_table BOOLEAN NOT NULL DEFAULT 0;

-- 更新现有记录，设置默认值（可选，因为 DEFAULT 已经设置为 0）
-- UPDATE northbound_tdengine SET auto_create_table = 0 WHERE auto_create_table IS NULL;

-- ============================================
-- 迁移完成
-- ============================================
