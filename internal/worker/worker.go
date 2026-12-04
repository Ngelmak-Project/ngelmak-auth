package worker

import "context"

type Worker interface {
	Name() string
	Run(ctx context.Context)
}
