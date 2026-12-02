package jobs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

type Runner struct {
	EngineBin string
	DockerBin string
}

type ExecSpec struct {
	Name string
	Args []string
	Dir  string
	Env  []string
}

func (r *Runner) Run(ctx context.Context, spec ExecSpec, logw io.Writer) execResult {
	if spec.Name == "" {
		return execResult{ExitCode: -1, Err: errors.New("empty command")}
	}
	if logw != nil {
		fmt.Fprintf(logw, "$ %s %s\n", spec.Name, strings.Join(quoteArgs(spec.Args), " "))
	}
	cmd := exec.CommandContext(ctx, spec.Name, spec.Args...)
	cmd.Dir = spec.Dir
	if len(spec.Env) > 0 {
		cmd.Env = mergeEnv(os.Environ(), spec.Env)
	}
	if logw != nil {
		cmd.Stdout = logw
		cmd.Stderr = logw
	}
	err := cmd.Run()
	res := execResult{Err: err}
	if cmd.ProcessState != nil {
		res.ExitCode = cmd.ProcessState.ExitCode()
	} else {
		res.ExitCode = -1
	}
	if ctx.Err() != nil {
		res.Err = ctx.Err()
	}
	return res
}

// mergeEnv applies overrides last so a child process sees the intended value
// even when the parent already exported the same key.
func mergeEnv(base, overrides []string) []string {
	out := append([]string(nil), base...)
	for _, kv := range overrides {
		key, _, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		filtered := out[:0]
		for _, existing := range out {
			if !strings.HasPrefix(existing, key+"=") {
				filtered = append(filtered, existing)
			}
		}
		out = append(filtered, kv)
	}
	return out
}

func quoteArgs(args []string) []string {
	out := make([]string, len(args))
	for i, a := range args {
		if strings.ContainsAny(a, " \t\"") {
			out[i] = `"` + strings.ReplaceAll(a, `"`, `\"`) + `"`
		} else {
			out[i] = a
		}
	}
	return out
}
