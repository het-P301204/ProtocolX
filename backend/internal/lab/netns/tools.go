package netns

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// toolDirs are the only directories searched for system tools. PATH is not
// consulted, so a writable directory early in PATH cannot shadow ip or tc.
var toolDirs = []string{"/usr/sbin", "/sbin", "/usr/bin", "/bin"}

// KnownTools are the only binaries the executor may start by name.
var KnownTools = []string{"ip", "tc", "sysctl", "tcpdump", "nstat", "ss", "unshare"}

// ResolveTools returns absolute paths for every known tool that exists.
func ResolveTools() map[string]string {
	out := map[string]string{}
	for _, t := range KnownTools {
		for _, d := range toolDirs {
			p := filepath.Join(d, t)
			if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
				out[t] = p
				break
			}
		}
	}
	return out
}

// Resolve maps a Cmd onto an absolute binary and argv: the Tool becomes its
// fixed path and any "@tool" argument (used after `ip netns exec NS`) is
// replaced by that tool's path. Unknown tools are refused.
func Resolve(tools map[string]string, c Cmd) (string, []string, error) {
	bin, ok := tools[c.Tool]
	if !ok {
		return "", nil, fmt.Errorf("netns: tool %q not available", c.Tool)
	}
	args := make([]string, len(c.Args))
	for i, a := range c.Args {
		if strings.HasPrefix(a, "@") {
			p, ok := tools[a[1:]]
			if !ok {
				return "", nil, fmt.Errorf("netns: tool %q not available", a[1:])
			}
			a = p
		}
		args[i] = a
	}
	return bin, args, nil
}
