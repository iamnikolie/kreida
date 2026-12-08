package cmd

import (
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/iamnikolie/kreida/internal/share"
	"github.com/spf13/cobra"
)

// lanIPs lists this machine's IPv4 addresses on non-loopback interfaces that are up.
func lanIPs() []string {
	var out []string

	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}

	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}

		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}

		for _, ad := range addrs {
			if ipn, ok := ad.(*net.IPNet); ok && ipn.IP.To4() != nil {
				out = append(out, ipn.IP.String())
			}
		}
	}

	return out
}

// lanWarning is said wherever share links go out on the LAN: the server speaks plain HTTP there.
const lanWarning = "warning: on the LAN the link travels as plain HTTP: anyone on the network who sees it or the traffic can open the board"

// parseFor reads a link's lifetime: a Go duration (90m, 12h) or whole days (7d).
func parseFor(s string) (time.Duration, error) {
	if s == "" {
		return 0, nil
	}

	var (
		d   time.Duration
		err error
	)

	if days, ok := strings.CutSuffix(s, "d"); ok {
		var n int

		n, err = strconv.Atoi(days)
		d = time.Duration(n) * 24 * time.Hour
	} else {
		d, err = time.ParseDuration(s)
	}

	if err != nil || d <= 0 {
		return 0, fmt.Errorf("--for %q: want a positive time like 12h or 7d", s)
	}

	return d, nil
}

// expiryNote is how a link's expiry reads in kreida's output.
func expiryNote(l share.Link, now time.Time) string {
	switch {
	case l.Expires == "":
		return ""
	case l.ExpiredAt(now):
		return "expired " + l.Expires
	default:
		return "expires " + l.Expires
	}
}

func newShareCmd(a *App) *cobra.Command {
	var (
		lan     bool
		lifeFor string
	)

	c := &cobra.Command{
		Use: "share <name> [--lan] [--for 7d]", Short: "Read-only live link for a client", Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			rt, err := a.env()
			if err != nil {
				return err
			}

			name := arg(args, 0)
			if _, err := rt.need(name); err != nil {
				return err
			}

			ttl, err := parseFor(lifeFor)
			if err != nil {
				return err
			}

			link, err := (share.Store{Paths: rt.paths}).ShareFor(name, ttl)
			if err != nil {
				return err
			}

			token := link.Token

			ctl := rt.control(a.Exe)

			var want *bool
			if lan {
				want = &lan
			}

			if err := ctl.Up(want); err != nil {
				return err
			}

			h, _ := ctl.Health()

			fmt.Fprintf(a.Out, "%s/s/%s\n", rt.url(), token)

			if h.LAN {
				for _, ip := range lanIPs() {
					fmt.Fprintf(a.Out, "http://%s:%d/s/%s\n", ip, rt.port, token)
				}
			} else {
				fmt.Fprintln(a.Out, "(this machine only; kreida share <name> --lan to reach it from the local network)")
			}

			if note := expiryNote(link, time.Now()); note != "" {
				fmt.Fprintf(a.Out, "(%s; kreida unshare %s revokes it sooner)\n", note, name)
			}

			if h.LAN {
				fmt.Fprintf(a.Err, "%s; kreida unshare %s revokes it\n", lanWarning, name)
			}

			return nil
		},
	}

	c.Flags().BoolVar(&lan, "lan", false, "make the link reachable from other machines on the network")
	c.Flags().StringVar(&lifeFor, "for", "", "the link stops working after this long (12h, 7d); default: until kreida unshare")

	return c
}

func newUnshareCmd(a *App) *cobra.Command {
	return &cobra.Command{
		Use: "unshare <name>", Short: "Revoke the board's share link", Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			rt, err := a.env()
			if err != nil {
				return err
			}

			name := arg(args, 0)
			if _, err := rt.need(name); err != nil {
				return err
			}

			n, err := (share.Store{Paths: rt.paths}).Unshare(name)
			if err != nil {
				return err
			}

			if n > 0 {
				fmt.Fprintln(a.Out, "revoked")
			} else {
				fmt.Fprintln(a.Out, "not shared")
			}

			return nil
		},
	}
}

func newSharesCmd(a *App) *cobra.Command {
	return &cobra.Command{
		Use: "shares", Short: "List share links", Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			rt, err := a.env()
			if err != nil {
				return err
			}

			now := time.Now()

			for _, l := range (share.Store{Paths: rt.paths}).All() {
				line := fmt.Sprintf("%-24s /s/%s  %s", l.Board, l.Token, l.Created)
				if note := expiryNote(l, now); note != "" {
					line += "  " + note
				}

				fmt.Fprintln(a.Out, line)
			}

			return nil
		},
	}
}
