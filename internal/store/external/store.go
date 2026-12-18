package external

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store/external/wire"
)

const clientName = "blanc"

var ClientVersion = "dev"

type Store struct {
	sup      *supervisor
	cfg      Config
	lists    *listClient
	items    *itemClient
	statuses *statusClient
	feed     *feedClient
	log      *slog.Logger
}

var _ app.Store = (*Store)(nil)

func builtinStatuses() []wire.Status {
	return wire.StatusesFromDomain(domain.BuiltinStatuses())
}

func Spawn(ctx context.Context, command string, cfg Config, log *slog.Logger) (*Store, error) {
	log = log.With("component", "external-store", "command", command)
	dial := func() (Transport, error) { return startProcess(command, cfg.Args, log) }
	tr, err := dial()
	if err != nil {
		return nil, fmt.Errorf("start backend %q: %w", command, err)
	}
	return connect(ctx, tr, dial, cfg, log)
}

func Connect(ctx context.Context, tr Transport, cfg Config, log *slog.Logger) (*Store, error) {
	return connect(ctx, tr, nil, cfg, log)
}

func connect(ctx context.Context, tr Transport, dial dialFunc, cfg Config, log *slog.Logger) (*Store, error) {
	cfg = cfg.withDefaults()
	feed := newFeedClient(log)
	sup := newSupervisor(cfg, dial, feed, log)
	feed.attach(sup)
	if err := sup.start(ctx, tr); err != nil {
		return nil, err
	}
	return &Store{
		sup:      sup,
		cfg:      cfg,
		lists:    &listClient{sup: sup},
		items:    &itemClient{sup: sup},
		statuses: &statusClient{sup: sup},
		feed:     feed,
		log:      log,
	}, nil
}

func (s *Store) Name() string { return s.sup.backendName() }

func (s *Store) Lists() app.ListRepository { return s.lists }

func (s *Store) Items() app.ItemRepository { return s.items }

func (s *Store) Statuses() app.StatusRepository { return s.statuses }

func (s *Store) Changes() app.ChangeFeed { return s.feed }

func (s *Store) Call(ctx context.Context, method string, params, result any) error {
	return s.sup.call(ctx, method, params, result, false)
}

func (s *Store) Close() error {
	s.log.Debug("closing backend")
	s.sup.close(s.cfg.ShutdownGrace)
	return nil
}
