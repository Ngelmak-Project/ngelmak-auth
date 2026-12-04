package worker

import (
	"github.com/google/wire"
)

func NewWorkers() []Worker {
	return []Worker{}
}

var WorkerProviderSet = wire.NewSet(
	NewWorkers,
)
