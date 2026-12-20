package main

import (
	"context"
	_ "embed"
	"flag"
	"fmt"
	"go-rustdesk-server/command"
	"go-rustdesk-server/relay"
	"go-rustdesk-server/rendezvous"
	"go-rustdesk-server/transport"
	"os"
	"os/signal"
	"syscall"
	"time"
)

//go:embed config.toml
var defaultConfig []byte

func main() {
	os.Exit(run())
}

func run() int {
	var configPath string
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "run":
			flags := flag.NewFlagSet("run", flag.ContinueOnError)
			flags.SetOutput(os.Stderr)
			flags.StringVar(&configPath, "c", "", "path to config.toml")
			flags.StringVar(&configPath, "config", "", "path to config.toml")
			if err := flags.Parse(os.Args[2:]); err != nil {
				if err == flag.ErrHelp {
					return 0
				}
				return 2
			}
			if flags.NArg() != 0 {
				fmt.Fprintln(os.Stderr, "run does not accept positional arguments. Use run --help for options.")
				return 2
			}
		case "genkeypair":
			if len(os.Args) != 2 {
				command.PrintHelp()
				return 2
			}
			if err := command.GenerateKeyPair(os.Stdout); err != nil {
				transport.Error("%v", err)
				return 1
			}
			return 0
		case "validatekeypair":
			if len(os.Args) != 4 {
				command.PrintHelp()
				return 2
			}
			if err := command.ValidateKeyPair(os.Args[2], os.Args[3]); err != nil {
				transport.Error("%v", err)
				return 1
			}
			fmt.Println("Key pair is VALID")
			return 0
		case "version":
			command.PrintVersion()
		case "doctor":
			command.Doctor()
		case "help":
			command.PrintHelp()
			return 0
		default:
			command.PrintHelp()
			return 2
		}
	}
	if err := transport.LoadConfig(defaultConfig, configPath); err != nil {
		transport.Error("%v", err)
		return 1
	}
	if err := transport.PrepareDataDir(); err != nil {
		transport.Error("%v", err)
		return 1
	}
	if err := transport.Log(); err != nil {
		transport.Error("%v", err)
		return 1
	}
	defer transport.CloseLog()
	if err := transport.LoadKey(); err != nil {
		transport.Error("%v", err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	errors := make(chan error, 2)
	go func() { errors <- rendezvous.Run(ctx) }()
	go func() { errors <- relay.Run(ctx) }()
	completed := 0
	failed := false
	select {
	case <-ctx.Done():
		transport.Info("Shutting down")
	case err := <-errors:
		completed = 1
		failed = true
		if err != nil {
			transport.Error("%v", err)
		} else {
			transport.Error("critical service stopped unexpectedly")
		}
	}
	stop()
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	for completed < 2 {
		select {
		case err := <-errors:
			completed++
			if err != nil {
				transport.Error("%v", err)
			}
		case <-timer.C:
			transport.Error("Shutdown timed out")
			return 1
		}
	}
	if failed {
		return 1
	}
	return 0
}
