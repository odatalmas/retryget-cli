package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	defaultAttempts = 3
	defaultTimeout  = 10 * time.Second
	defaultBase     = 250 * time.Millisecond
	defaultMax      = 4 * time.Second
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("retryget", flag.ContinueOnError)
	fs.SetOutput(stderr)
	attempts := fs.Int("attempts", defaultAttempts, "total tries per URL")
	timeout := fs.Duration("timeout", defaultTimeout, "per-request timeout")
	baseDelay := fs.Duration("base-delay", defaultBase, "first backoff step")
	maxDelay := fs.Duration("max-delay", defaultMax, "backoff ceiling")
	if err := fs.Parse(reorderArgs(args)); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(stderr, "usage: retryget <urls.txt> [flags]")
		return 2
	}
	if *attempts < 1 || *timeout <= 0 || *baseDelay <= 0 || *maxDelay < *baseDelay {
		fmt.Fprintln(stderr, "invalid retry settings")
		return 2
	}
	file, err := os.Open(fs.Arg(0))
	if err != nil {
		fmt.Fprintf(stderr, "open: %v\n", err)
		return 1
	}
	defer file.Close()

	fetcher := &Fetcher{
		Client:    &http.Client{Timeout: *timeout},
		Sleep:     time.Sleep,
		BaseDelay: *baseDelay,
		MaxDelay:  *maxDelay,
	}
	return processURLs(file, stdout, stderr, fetcher, *attempts)
}

func reorderArgs(args []string) []string {
	valueFlags := map[string]bool{
		"--attempts":   true,
		"-attempts":    true,
		"--timeout":    true,
		"-timeout":     true,
		"--base-delay": true,
		"-base-delay":  true,
		"--max-delay":  true,
		"-max-delay":   true,
	}
	var flags []string
	var positional []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if strings.HasPrefix(arg, "-") {
			flags = append(flags, arg)
			if valueFlags[arg] && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		positional = append(positional, arg)
	}
	return append(flags, positional...)
}

func processURLs(r io.Reader, stdout, stderr io.Writer, fetcher *Fetcher, attempts int) int {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	lineNo := 0
	failures := 0
	for scanner.Scan() {
		lineNo++
		raw := strings.TrimSpace(scanner.Text())
		if raw == "" || strings.HasPrefix(raw, "#") {
			continue
		}
		target, err := parseTarget(raw)
		if err != nil {
			fmt.Fprintf(stderr, "line %d: %v\n", lineNo, err)
			failures++
			continue
		}
		result, err := fetcher.Fetch(context.Background(), target, attempts)
		if err != nil {
			fmt.Fprintf(stderr, "%s\tERR\t%v\n", target, err)
			failures++
			continue
		}
		fmt.Fprintf(stdout, "%s\t%d\t%d\t%s\n", target, result.StatusCode, result.Attempts, result.Duration.Round(time.Millisecond))
	}
	if err := scanner.Err(); err != nil {
		fmt.Fprintf(stderr, "read: %v\n", err)
		return 1
	}
	if failures > 0 {
		return 1
	}
	return 0
}
