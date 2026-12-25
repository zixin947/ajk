package cli

import (
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"time"

	"github.com/zixin947/ajk/internal/gui"
	"github.com/zixin947/ajk/internal/update"
)

// platformCommand runs what only one system has. nil elsewhere.
var platformCommand func(name string, args []string, out, errs io.Writer) (code int, known bool)

// platformHelp lists it.
var platformHelp string

func Main(version string) int { return run(version, os.Args[1:], os.Stdout, os.Stderr) }

func run(version string, args []string, out, errs io.Writer) int {
	if len(args) == 0 {
		args = []string{"help"}
		if gui.Desktop {
			args = []string{"app"} // what a double click on the app runs
		}
	}
	switch args[0] {
	case "help":
		fmt.Fprintln(out, "Usage: ajk help | app | version | update | clean | protect | history | undo [--run ID] | roots add|remove|list | scan [--no-agent-roots] [--json] [--root PATH]... | web [--addr 127.0.0.1:8080]"+platformHelp)
	case "update":
		if len(args) != 1 {
			return 2
		}
		if e := update.Run(version, out); e != nil {
			fmt.Fprintln(errs, e)
			return 1
		}
	case "app":
		if len(args) != 1 {
			return 2
		}
		if err := gui.RunApp(version); err != nil {
			fmt.Fprintln(errs, err)
			return 1
		}
	case "version":
		fmt.Fprintln(out, version)
	case "clean":
		return runClean(args[1:], os.Stdin, isTerminal(os.Stdin), out, errs)
	case "protect":
		return runProtect(args[1:], out, errs)
	case "undo":
		return runUndo(args[1:], out, errs)
	case "history":
		return runHistory(args[1:], out, errs)
	case "roots":
		return runRoots(args[1:], out, errs)
	case "scan":
		return runScan(args[1:], out, errs)
	case "web":
		flags := flag.NewFlagSet("web", flag.ContinueOnError)
		flags.SetOutput(errs)
		addr := flags.String("addr", "127.0.0.1:8080", "HTTP listen address")
		if err := flags.Parse(args[1:]); err != nil {
			if err == flag.ErrHelp {
				return 0
			}
			return 2
		}
		if flags.NArg() != 0 || *addr == "" {
			flags.Usage()
			return 2
		}
		bind, err := loopbackAddress(*addr)
		if err != nil {
			fmt.Fprintln(errs, err)
			return 2
		}
		listener, err := net.Listen("tcp", bind)
		if err != nil {
			fmt.Fprintln(errs, err)
			return 1
		}
		fmt.Fprintf(out, "http://%s\n", listener.Addr())
		server := http.Server{Handler: gui.Handler(gui.Options{Version: version}), ReadHeaderTimeout: 5 * time.Second}
		if err := server.Serve(listener); err != nil {
			fmt.Fprintln(errs, err)
			return 1
		}
	default:
		if platformCommand != nil {
			if code, known := platformCommand(args[0], args[1:], out, errs); known {
				return code
			}
		}
		fmt.Fprintf(errs, "unknown command: %s\n", args[0])
		return 2
	}
	return 0
}

// Pin localhost to a literal so a resolver cannot redirect the listener.
func loopbackAddress(addr string) (string, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "", err
	}
	if host == "localhost" {
		host = "127.0.0.1"
	}
	ip, err := netip.ParseAddr(host)
	if err != nil || !ip.IsLoopback() || ip.Is4In6() || ip.Zone() != "" {
		return "", fmt.Errorf("web requires a loopback address: %q", addr)
	}
	return net.JoinHostPort(ip.String(), port), nil
}
