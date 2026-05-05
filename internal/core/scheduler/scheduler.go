package scheduler

import (
	"log"
)

// Scheduler coordinates the execution of data collection tasks
type Scheduler struct {
}

func NewScheduler() *Scheduler {
	return &Scheduler{}
}

func (s *Scheduler) Start() {
	log.Println("Scheduler started")
}

func (s *Scheduler) Stop() {
	log.Println("Scheduler stopped")
}
