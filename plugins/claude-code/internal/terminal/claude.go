package terminal

type Claude struct {
	Bin  string
	Args []string
}

func (c Claude) command(background bool, tail ...string) []string {
	argv := append([]string{c.Bin}, c.Args...)
	if background {
		argv = append(argv, "--bg")
	}
	return append(argv, tail...)
}

func (c Claude) start(spec StartSpec, prompt string) []string {
	return c.command(false, "--session-id", spec.SessionID, "--name", spec.Name, "--", prompt)
}

func (c Claude) startBackground(spec StartSpec) []string {
	return c.command(true, "--name", spec.Name)
}

func (c Claude) resume(spec ResumeSpec, background bool) []string {
	return c.command(background, "--resume", spec.SessionID)
}
