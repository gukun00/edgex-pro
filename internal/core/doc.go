// Package core provides the foundational infrastructure for the
// industrial edge gateway system.
//
// This package serves as a namespace container for specialized sub-packages:
//   - managers: Device and channel management components
//   - scheduler: Task scheduling and performance optimization
//   - conf: Configuration management
//   - registry: Service registration and discovery
//
// The core package itself contains minimal code (core.go) and primarily
// exists to organize related functionality into logical modules.
//
// Architecture Overview:
//   ┌─────────────────────────────────────┐
//   │         Application Layer           │
//   │    (cmd/main.go, internal/server)   │
//   └──────────────┬──────────────────────┘
//                  │
//   ┌──────────────▼──────────────────────┐
//   │         Core Infrastructure         │
//   │  ┌──────────┐  ┌─────────────────┐  │
//   │  │ managers │  │   scheduler     │  │
//   │  └──────────┘  └─────────────────┘  │
//   │  ┌──────────┐  ┌─────────────────┐  │
//   │  │   conf   │  │   registry      │  │
//   │  └──────────┘  └─────────────────┘  │
//   └─────────────────────────────────────┘
//
// For detailed documentation, see the individual sub-packages.
package core
