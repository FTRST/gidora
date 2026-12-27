package notifications

import (
	"context"
	"errors"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
)

const (
	// Proxies end connections on which nothing happens, often after a minute.
	beatPause    = 25 * time.Second
	writeTimeout = 5 * time.Second
	// How long it takes until everyone has been told to read again.
	spread = 5 * time.Second
)

// Live tells the pages that are open when something changed for their account.
// It never says what: they read that themselves, with the usual checks.
type Live struct {
	DB *pgxpool.Pool
	// PerAccount and Total limit the open streams. With 0 they are 10 and 5000.
	PerAccount, Total int

	mu        sync.Mutex
	listening bool
	ended     chan struct{} // closed when Run ends, nil before it listens
	// Each stream has room for one event. More wouldn't say more.
	streams map[string]map[chan struct{}]bool
	total   int
}

// Run passes on news from the database until ctx ends. Then it ends all
// streams, so that they don't keep the server from stopping.
func (l *Live) Run(ctx context.Context) {
	ended := make(chan struct{})
	defer func() {
		l.mu.Lock()
		l.listening = false
		l.mu.Unlock()
		close(ended)
	}()
	wait := time.Second
	for {
		began := time.Now()
		err := l.listen(ctx, ended)
		if ctx.Err() != nil {
			return
		}
		slog.Warn("news from the database stopped and will be asked for again", "error", err)
		if time.Since(began) > time.Minute {
			wait = time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = min(2*wait, 30*time.Second)
	}
}

// listen returns when its connection breaks. It isn't one of the pool, where it
// would be missing for requests.
func (l *Live) listen(ctx context.Context, ended chan struct{}) error {
	conn, err := pgx.ConnectConfig(ctx, l.DB.Config().ConnConfig)
	if err != nil {
		return err
	}
	defer func() {
		closing, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = conn.Close(closing)
	}()
	if _, err := conn.Exec(ctx, "LISTEN gidora_news"); err != nil {
		return err
	}
	l.mu.Lock()
	l.listening, l.ended = true, ended
	// What happened in the meantime went unheard.
	for _, streams := range l.streams {
		for news := range streams {
			time.AfterFunc(rand.N(spread), func() { tell(news) })
		}
	}
	l.mu.Unlock()
	for {
		waiting, cancel := context.WithTimeout(ctx, time.Minute)
		n, err := conn.WaitForNotification(waiting)
		cancel()
		switch {
		case err == nil:
			l.mu.Lock()
			for news := range l.streams[n.Payload] {
				tell(news)
			}
			l.mu.Unlock()
		case ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded):
			// Without news, a connection that is gone looks like a quiet one.
			asking, cancel := context.WithTimeout(ctx, 10*time.Second)
			err := conn.Ping(asking)
			cancel()
			if err != nil {
				return err
			}
		default:
			return err
		}
	}
}

func tell(news chan struct{}) {
	select {
	case news <- struct{}{}:
	default: // it has yet to pass on the last one
	}
}

// join adds a stream, unless there are too many.
func (l *Live) join(account string) (news, ended chan struct{}, err error) {
	perAccount, total := l.PerAccount, l.Total
	if perAccount == 0 {
		perAccount = 10
	}
	if total == 0 {
		total = 5000
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	switch {
	case !l.listening || l.total >= total:
		return nil, nil, httpapi.Fail(http.StatusServiceUnavailable, "News can't be sent right now. Ask for the notifications from time to time.")
	case len(l.streams[account]) >= perAccount:
		return nil, nil, httpapi.Fail(http.StatusTooManyRequests, "This account has too many open streams. Ask for the notifications from time to time.")
	}
	if l.streams == nil {
		l.streams = map[string]map[chan struct{}]bool{}
	}
	if l.streams[account] == nil {
		l.streams[account] = map[chan struct{}]bool{}
	}
	news = make(chan struct{}, 1)
	l.streams[account][news] = true
	l.total++
	return news, l.ended, nil
}

func (l *Live) leave(account string, news chan struct{}) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.streams[account], news)
	if len(l.streams[account]) == 0 {
		delete(l.streams, account)
	}
	l.total--
}

func (l *Live) stream(w http.ResponseWriter, r *http.Request, u auth.User, session auth.Session) error {
	news, ended, err := l.join(u.AccountID)
	if err != nil {
		w.Header().Set("Retry-After", "300")
		return err
	}
	defer l.leave(u.AccountID, news)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store, no-transform")

	out := http.NewResponseController(w)
	// The connection may be used for another request.
	defer func() { _ = out.SetWriteDeadline(time.Time{}) }()
	send := func(event string) bool {
		_ = out.SetWriteDeadline(time.Now().Add(writeTimeout))
		_, err := w.Write([]byte("event: " + event + "\ndata: 1\n\n"))
		return err == nil && out.Flush() == nil
	}
	// The page may have read before this stream began.
	if !send("news") {
		return nil
	}
	beat := time.NewTicker(beatPause)
	defer beat.Stop()
	for {
		event := "beat"
		select {
		case <-r.Context().Done():
			return nil
		case <-ended:
			return nil
		case <-news:
			event = "news"
		case <-beat.C:
		}
		// If the database can't say, the page connects again later.
		if ok, err := session.Lasts(); err != nil || !ok || !send(event) {
			return nil
		}
		if event == "beat" {
			continue
		}
		// What happens in the next second becomes one event.
		select {
		case <-r.Context().Done():
			return nil
		case <-ended:
			return nil
		case <-time.After(time.Second):
		}
	}
}
