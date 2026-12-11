package strand

import (
	"os"
	"path/filepath"
	"strings"
)

// Config says where repos and strands live. Every field can be overridden
// from the environment so teammates with other layouts can use strand as-is.
type Config struct {
	Root         string // where source repos live (STRAND_ROOT, default ~/projects)
	Home         string // where strands live (STRAND_HOME, default $STRAND_ROOT/.features)
	BranchPrefix string // prepended to branch names (STRAND_BRANCH_PREFIX, e.g. "cody/")
}

func LoadConfig() (Config, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Config{}, err
	}
	root := envPath("STRAND_ROOT", home, filepath.Join(home, "projects"))
	return Config{
		Root:         root,
		Home:         envPath("STRAND_HOME", home, filepath.Join(root, ".features")),
		BranchPrefix: os.Getenv("STRAND_BRANCH_PREFIX"),
	}, nil
}

func envPath(key, home, def string) string {
	v := os.Getenv(key)
	switch {
	case v == "":
		return def
	case v == "~":
		return home
	case strings.HasPrefix(v, "~/"):
		return filepath.Join(home, v[2:])
	}
	return v
}
