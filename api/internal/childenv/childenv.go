package childenv

import "os"

var inherited = []string{"PATH", "HOME", "TMPDIR", "LANG", "LC_ALL", "LC_CTYPE"}

func Minimal(set ...string) []string {
	env := make([]string, 0, len(inherited)+len(set))
	for _, name := range inherited {
		if value, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+value)
		}
	}
	return append(env, set...)
}
