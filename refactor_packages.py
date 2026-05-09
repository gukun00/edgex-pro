#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
三包重构脚本 - 移动文件并修改 package 声明
"""
import os
import shutil
import re

CORE_PATH = r"C:\Users\77414\GolandProjects\edgex\internal\core"

# 定义文件分组
MANAGERS_FILES = [
    "channel_manager.go", "channel_manager_v2.go",
    "northbound_manager.go", "northbound_manager_ext.go",
    "device_manager.go", "system_manager.go",
    "driver_manager.go", "config_persister.go",
    "channel_registry.go", "device_storage_manager.go"
]

SCHEDULER_FILES = [
    "device_scheduler.go", "collection_scheduler.go",
    "state_coordinator.go", "node_status.go",
    "rtt_manager.go", "mtu_manager.go", "gap_optimizer.go",
    "protocol_adapter.go", "device_adapter.go", "scheduler.go"
]

SERVICES_FILES = [
    "edge_compute_manager.go", "shadow_core.go",
    "shadow_ingress.go", "virtual_shadow_engine.go",
    "shadow_device_optimizer.go", "pipeline.go"
]

def move_and_update_package(files, dest_dir, new_package):
    """移动文件并更新 package 声明"""
    dest_path = os.path.join(CORE_PATH, dest_dir)
    os.makedirs(dest_path, exist_ok=True)
    
    for filename in files:
        src = os.path.join(CORE_PATH, filename)
        if os.path.exists(src):
            print(f"Processing: {filename} -> {new_package}")
            
            # 读取文件 (UTF-8)
            with open(src, 'r', encoding='utf-8') as f:
                content = f.read()
            
            # 替换 package 声明
            content = re.sub(r'^package core\s*$', f'package {new_package}', content, flags=re.MULTILINE)
            
            # 写回文件
            dst = os.path.join(dest_path, filename)
            with open(dst, 'w', encoding='utf-8', newline='\n') as f:
                f.write(content)
            
            # 删除原文件
            os.remove(src)
            print(f"  ✓ Moved to {dest_dir}/")
        else:
            print(f"  ✗ File not found: {filename}")

if __name__ == "__main__":
    print("Starting three-package refactoring...")
    print("=" * 60)
    
    print("\n1. Moving managers files...")
    move_and_update_package(MANAGERS_FILES, "managers", "managers")
    
    print("\n2. Moving scheduler files...")
    move_and_update_package(SCHEDULER_FILES, "scheduler", "scheduler")
    
    print("\n3. Moving services files...")
    move_and_update_package(SERVICES_FILES, "services", "services")
    
    print("\n" + "=" * 60)
    print("✅ File move complete!")
    print("⚠️  Next: Fix imports and compilation errors")
