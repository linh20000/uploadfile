package domain

import "context"

type IWorkProcessor interface {
	Process(ctx context.Context, sessionID string) error
}

type IMessageBroker interface {
	Subscribe(ctx context.Context, channel string) (<-chan string, error)
}
