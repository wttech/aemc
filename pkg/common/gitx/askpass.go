package gitx

import (
	"strings"
)

// Git asks a program named in GIT_ASKPASS for a user name and a password, passing the prompt as the only argument.
// AEM Compose names its own binary there, marked by AskpassEnv, so a password never lands in a file, an argument or a URL:
// it stays in the environment of the git process and its child.
const (
	AskpassEnv         = "AEMC_GIT_ASKPASS"
	askpassUsernameEnv = "AEMC_GIT_ASKPASS_USERNAME"
	askpassPasswordEnv = "AEMC_GIT_ASKPASS_PASSWORD"
)

// Credentials are a user name and a password for an HTTPS remote. Empty ones leave git to its own credential helpers.
type Credentials struct {
	Username string
	Password string
}

// Set tells whether a password is given.
func (c Credentials) Set() bool {
	return c.Password != ""
}

// Remote is how git reaches a remote: given credentials replace git's credential helpers, so a stale stored password
// is not used and the given one is not stored; without them, git's own helpers answer. Terminal prompts are allowed
// only on a terminal, so a CI job fails at once instead of waiting for input.
func (g Git) Remote(credentials Credentials, askpass string, terminal bool) Git {
	r := g
	r.Args = append([]string{}, g.Args...)
	r.Env = append([]string{}, g.Env...)
	if credentials.Set() {
		r.Args = append(r.Args, "-c", "credential.helper=")
		r.Env = append(r.Env,
			"GIT_ASKPASS="+askpass,
			AskpassEnv+"=1",
			askpassUsernameEnv+"="+credentials.Username,
			askpassPasswordEnv+"="+credentials.Password,
		)
		r.Secrets = append(append([]string{}, g.Secrets...), credentials.Password)
	}
	if credentials.Set() || !terminal {
		r.Env = append(r.Env, "GIT_TERMINAL_PROMPT=0")
	}
	return r
}

// AskpassAnswer answers a git prompt from the environment: the user name to 'Username for …', the password otherwise;
// ok is false when the process was not started as git's askpass program.
func AskpassAnswer(args []string, getenv func(string) string) (answer string, ok bool) {
	if getenv(AskpassEnv) == "" {
		return "", false
	}
	prompt := ""
	if len(args) > 1 {
		prompt = args[1]
	}
	if strings.HasPrefix(strings.ToLower(prompt), "username") {
		return getenv(askpassUsernameEnv), true
	}
	return getenv(askpassPasswordEnv), true
}
