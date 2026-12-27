package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

func launch(ctx context.Context, task Task) error {
	if task.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(task.Timeout)*time.Second)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, task.Command[0], task.Command[1:]...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	fmt.Fprintf(os.Stderr, "start %s (%d slots)\n", task.ID, task.Slots)
	err := cmd.Run()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err == nil {
		fmt.Fprintf(os.Stderr, "done  %s\n", task.ID)
	}
	return err
}

func cli(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("relaydag", flag.ContinueOnError)
	state := flags.String("state", ".relaydag.json", "checkpoint path")
	planOnly := flags.Bool("plan", false, "validate and print downstream cost by task")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 1 {
		return fmt.Errorf("usage: relaydag [-plan] [-state PATH] workflow.json")
	}
	f, err := os.Open(flags.Arg(0))
	if err != nil {
		return err
	}
	defer f.Close()
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	var p Plan
	if err := dec.Decode(&p); err != nil {
		return err
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("unexpected data after workflow")
	}
	g, err := compile(p)
	if err != nil {
		return err
	}
	if *planOnly {
		for i, t := range g.Tasks {
			fmt.Printf("%s\tcritical_cost=%d\tslots=%d\n", t.ID, g.Priority[i], t.Slots)
		}
		return nil
	}
	wd, err := os.Getwd()
	if err != nil {
		return err
	}
	dir, err := filepath.EvalSymlinks(wd)
	if err != nil {
		return err
	}
	lock, err := lockState(*state)
	if err != nil {
		return err
	}
	defer lock.Close()
	key := g.fingerprint(dir)
	done, err := readState(*state, key)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "checkpoint: %d/%d tasks already complete\n", len(done), len(p.Tasks))
	return g.run(ctx, done, func(d map[string]bool) error { return writeState(*state, key, d) }, launch)
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := cli(ctx, os.Args[1:])
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
