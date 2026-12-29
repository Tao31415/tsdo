package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"tsdo/internal/apiclient"
	"tsdo/internal/group"
	"tsdo/internal/i18n"
)

func newDevicesCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "devices [create|nearby|approve|cancel-nearby|invite|join|recover|cancel-join|cancel-invite|pause|resume|end] [member-id|all]",
		Short: "add a device or manage the local device group",
		RunE: func(cmd *cobra.Command, args []string) error {
			action := ""
			if len(args) >= 1 {
				action = args[0]
			}
			switch action {
			case "pause", "resume":
				if len(args) != 2 {
					return errors.New(i18n.T("group.pauseUsage"))
				}
			case "", "create", "nearby", "approve", "cancel-nearby", "invite", "join", "recover", "cancel-join", "cancel-invite", "end":
				if len(args) > 1 {
					return errors.New(i18n.T("group.usage"))
				}
			default:
				return errors.New(i18n.T("group.usage"))
			}
			cl, err := ensureClient(resolveConfig())
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if action == "create" {
				g, err := cl.CreateGroup()
				if err != nil {
					return err
				}
				fmt.Fprintln(out, i18n.T("group.created"))
				printGroup(out, g)
				return nil
			}
			if action == "invite" {
				g, err := cl.GetGroup()
				if err != nil {
					return err
				}
				if !g.CanInvite() {
					return errors.New(i18n.T("api.group_not_admin"))
				}
				fmt.Fprintln(out, i18n.T("group.mergeWarning"))
				invite, err := cl.CreateInvitation()
				if err != nil {
					return err
				}
				fmt.Fprintln(out, i18n.T("group.invited"))
				fmt.Fprintln(out, invite.Token)
				fmt.Fprintln(out, i18n.T("group.inviteExpiry", invite.ExpiresAt.Local().Format(time.RFC3339)))
				return nil
			}
			if action == "cancel-invite" {
				if err := cl.CancelInvitations(); err != nil {
					return err
				}
				fmt.Fprintln(out, i18n.T("group.inviteCancelled"))
				return nil
			}
			g, err := cl.GetGroup()
			if err != nil {
				return err
			}
			if g.State == group.Unavailable {
				return errors.New(i18n.T("cli.err.group"))
			}
			switch action {
			case "pause", "resume":
				target := pauseTarget(g, args[1])
				if target == "" {
					return errors.New(i18n.T("group.pauseTarget"))
				}
				view, err := cl.SetPause(g, target, action == "pause")
				if err != nil {
					return err
				}
				fmt.Fprintln(out, apiclient.PauseNotice(view, target))
				return printDevices(out, cl, view)
			case "nearby", "approve", "cancel-nearby":
				return runNearby(cl, g, action, cmd.InOrStdin(), out)
			case "recover":
				view, err := cl.RecoverJoin()
				if err != nil {
					return err
				}
				switch {
				case view.AckPending:
					fmt.Fprintln(out, i18n.T("group.ackPending"))
				case g.AckPending:
					fmt.Fprintln(out, i18n.T("group.ackDone"))
				default:
					fmt.Fprintln(out, i18n.T("group.recovered"))
				}
			case "end", "cancel-join":
				discard := action == "cancel-join"
				if discard && g.PendingJoin == "" {
					return errors.New(i18n.T("api.group_join_changed"))
				}
				if !discard && !g.CanEnd() {
					return errors.New(i18n.T("api.group_changed"))
				}
				if discard {
					fmt.Fprint(out, i18n.T("group.confirmCancelJoin"))
				} else {
					fmt.Fprint(out, i18n.T("group.confirm", g.ID))
				}
				answer, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
				switch strings.ToLower(strings.TrimSpace(answer)) {
				case "y", "yes", "是":
					if discard {
						if _, err = cl.CancelJoin(g); err != nil {
							return err
						}
						fmt.Fprintln(out, i18n.T("group.joinCancelled"))
						return nil
					}
					if _, err = cl.EndGroup(g); err != nil {
						return err
					}
					fmt.Fprintln(out, i18n.T("group.ended"))
				default:
					fmt.Fprintln(out, i18n.T("group.cancelled"))
				}
			case "join":
				if g.PendingJoin != "" {
					return errors.New(i18n.T("api.group_join_pending"))
				}
				fmt.Fprint(out, i18n.T("group.mergeWarning"), "\n", i18n.T("group.invitePrompt"))
				data, readErr := io.ReadAll(io.LimitReader(cmd.InOrStdin(), 16384))
				if readErr != nil {
					return readErr
				}
				token := strings.TrimSpace(string(data))
				if token == "" {
					return errors.New(i18n.T("api.group_invitation"))
				}
				view, err := cl.JoinGroup(token)
				if err != nil {
					return err
				}
				if view.AckPending {
					fmt.Fprintln(out, i18n.T("group.ackPending"))
				} else {
					fmt.Fprintln(out, i18n.T("group.joined"))
				}
				return nil
			default:
				fmt.Fprintln(out, i18n.T("group.title"))
				if err := printDevices(out, cl, g); err != nil {
					return err
				}
				if g.Nearby != nil {
					printNearby(out, g)
				} else if g.CanInvite() {
					fmt.Fprintln(out, "  tsdo devices nearby  "+i18n.T("near.open"))
				} else if g.State == group.Independent && !g.PreviousGroup && g.PendingJoin == "" {
					fmt.Fprintln(out, "  tsdo devices nearby  "+i18n.T("near.find"))
				}
				if g.State == group.Independent && g.PendingJoin == "" && g.Nearby == nil {
					fmt.Fprintln(out, "  tsdo devices create  "+i18n.T("group.create"))
					fmt.Fprintln(out, "  tsdo devices join    "+i18n.T("group.join"))
				} else if g.CanEnd() {
					fmt.Fprintln(out, "  tsdo devices end     "+i18n.T("group.end"))
				}
			}
			return nil
		},
	}
}

// Resolve a display prefix against the entire displayed roster, including
// self. Never interpret a hostname, node or row position as a member.
func pauseTarget(g group.Status, arg string) string {
	if g.State != group.Active {
		return ""
	}
	if arg == "all" {
		return arg
	}
	if len(arg) < 8 {
		return ""
	}
	match := ""
	for _, m := range g.Members {
		if strings.HasPrefix(m.ID, arg) {
			if match != "" || m.ID == g.MemberID {
				return ""
			}
			match = m.ID
		}
	}
	return match
}

func printGroup(w io.Writer, g group.Status) {
	switch g.State {
	case group.Independent:
		fmt.Fprintln(w, i18n.T("group.independent"))
		if g.PreviousGroup {
			fmt.Fprintln(w, i18n.T("group.previous"))
		}
	case group.Active:
		fmt.Fprintln(w, i18n.T("group.roster", g.ID, g.Version))
		role := "group.role." + g.Role
		if i18n.T(role) == role {
			role = "group.admin"
		}
		fmt.Fprintln(w, i18n.T(role, len(g.Members), shortID(g.MemberID)))
	default:
		fmt.Fprintln(w, i18n.T("cli.err.group"))
		return
	}
	if g.PendingJoin != "" {
		fmt.Fprintln(w, i18n.T("group.pending"))
		fmt.Fprintln(w, "  tsdo devices recover      "+i18n.T("group.recover"))
		fmt.Fprintln(w, "  tsdo devices cancel-join  "+i18n.T("group.cancelJoin"))
	} else if g.AckPending {
		fmt.Fprintln(w, i18n.T("group.ackPending"))
		fmt.Fprintln(w, "  tsdo devices recover      "+i18n.T("group.retryAck"))
	}
	if g.State == group.Active {
		if g.PausedAll {
			fmt.Fprintln(w, i18n.T("group.pausedAll"))
		}
		fmt.Fprintln(w, i18n.T("group.pauseUsage"))
		fmt.Fprintln(w, i18n.T("group.pauseHelp"))
	} else {
		fmt.Fprintln(w, i18n.T("group.pairing"))
	}
}

// Keep current authority, direct contacts and operation origins distinct.
func printDevices(w io.Writer, cl *apiclient.Client, g group.Status) error {
	printGroup(w, g)
	if msg := apiclient.NearbyFailure(g); msg != "" {
		fmt.Fprintln(w, msg)
	}
	if g.State != group.Active {
		fmt.Fprintln(w, i18n.T("origin.hint"))
		return nil
	}
	st, err := cl.GetSyncStatus()
	if err != nil {
		return err
	}
	nodes, err := cl.GetNodes()
	if err != nil {
		return err
	}
	if st.HasConflict() {
		fmt.Fprintln(w, i18n.T("api.source_conflict"))
	}
	fmt.Fprintln(w, i18n.T("group.members"))
	for _, line := range st.MemberLines(g, nodes) {
		fmt.Fprintln(w, "  "+line)
	}
	if len(g.Members) > 1 {
		fmt.Fprintln(w, i18n.T("group.sync", st.Online(), len(g.Members)-1))
		if st.Online() == 0 && !g.SyncPaused() && !st.HasConflict() {
			fmt.Fprintln(w, i18n.T("group.waiting"))
		}
	}
	fmt.Fprintln(w, i18n.T("tui.nodes.title"))
	if len(nodes.Nodes) == 0 {
		fmt.Fprintln(w, "  "+i18n.T("tui.nodes.empty"))
	}
	for _, n := range nodes.Nodes {
		fmt.Fprintln(w, "  "+n.Label())
		for _, detail := range n.Details() {
			fmt.Fprintln(w, "    "+detail)
		}
	}
	fmt.Fprintln(w, i18n.T("origin.hint"))
	return nil
}
