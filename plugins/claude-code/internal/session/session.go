package session

import "time"

type Unreachable struct {
	message string
	reason  string
}

func (e *Unreachable) Error() string  { return e.message }
func (e *Unreachable) Reason() string { return e.reason }

var (
	ErrNotFound  = &Unreachable{message: "no such session", reason: "no such session"}
	ErrNotLive   = &Unreachable{message: "session is not running", reason: "the session is not running"}
	ErrNoInbox   = &Unreachable{message: "session has no inbox", reason: "the session has no inbox"}
	ErrAmbiguous = &Unreachable{message: "more than one session matches", reason: "more than one session matches"}
)

type Session struct {
	ID         string
	PID        int
	Name       string
	Cwd        string
	Kind       string
	Status     string
	Version    string
	SocketPath string
	Tmux       string
	UpdatedAt  time.Time
}

type Source interface {
	Live() ([]Session, error)
}

type Finder interface {
	Find(id string) (Session, error)
}

const NewID = "new"
