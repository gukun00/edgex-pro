#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""Move scheduler files to scheduler package"""
import os
import re

CORE_PATH = r"C:\Users\77414\GolandProjects\edgex\internal\core"
SCHEDULER_FILES = [
    "collection_scheduler.go",
    "scheduler.go",
    "rtt_manager.go",
    "mtu_manager.go",
    "gap_optimizer.go",
    "protocol_adapter.go",
    "device_adapter.go"
]

for filename in SCHEDULER_FILES:
    src = os.path.join(CORE_PATH, filename)
    if os.path.exists(src):
        print(f"Processing: {filename}")
        
        # Read file (UTF-8)
        with open(src, 'r', encoding='utf-8') as f:
            content = f.read()
        
        # Replace package declaration
        content = re.sub(r'^package core\s*$', 'package scheduler', content, flags=re.MULTILINE)
        
        # Write to scheduler directory
        dst = os.path.join(CORE_PATH, "scheduler", filename)
        with open(dst, 'w', encoding='utf-8', newline='\n') as f:
            f.write(content)
        
        # Remove original file
        os.remove(src)
        print(f"  ✓ Moved to scheduler/")
    else:
        print(f"  ✗ Not found: {filename}")

print("\n✅ Done!")
