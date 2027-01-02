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
		Use:   "devices [create|nearby|approve|approve-replacement|cancel-nearby|invite|replace|join|recover|cancel-join|cancel-invite|pause|resume|remove|transfer|accept-transfer|decline-transfer|cancel-transfer|rebuild|open-migration|migrate|approve-migration|confirm-migration|cancel-migration|leave|end] [member-id|all]",
		Short: "add a device or manage the local device group",
		RunE: func(cmd *cobra.Command, args []string) error {
			action := ""
			if len(args) >= 1 {
				action = args[0]
			}
			switch action {
			case "replace", "approve-replacement":
				if len(args) != 2 {
					if action == "replace" {
						return errors.New(i18n.T("group.replaceUsage"))
					}
					return errors.New(i18n.T("near.replaceUsage"))
				}
			case "approve-migration":
				if len(args) > 2 {
					return errors.New(i18n.T("migration.replaceUsage"))
				}
			case "transfer":
				if len(args) != 2 {
					return errors.New(i18n.T("transfer.usage"))
				}
			case "remove":
				if len(args) != 2 {
					return errors.New(i18n.T("group.removeUsage"))
				}
			case "pause", "resume":
				if len(args) != 2 {
					return errors.New(i18n.T("group.pauseUsage"))
				}
			case "accept-transfer", "cancel-transfer", "decline-transfer", "", "create", "nearby", "approve", "cancel-nearby", "invite", "join", "recover", "cancel-join", "cancel-invite", "rebuild", "open-migration", "migrate", "confirm-migration", "cancel-migration", "leave", "end":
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
			if action != "" && cl.Protection != "" {
				return errors.New(i18n.T("cli.err." + cl.Protection))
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
			case "invite", "replace", "remove", "transfer", "accept-transfer", "decline-transfer", "cancel-transfer", "nearby", "end", "leave":
				if g.SuccessionConflict {
					return errors.New(i18n.T("api.group_succession_conflict"))
				}
				if g.SuccessionPending && action != "leave" {
					return errors.New(i18n.T("api.group_succession_pending"))
				}
			}
			switch action {
			case "transfer", "accept-transfer", "decline-transfer", "cancel-transfer":
				step := strings.TrimSuffix(action, "-transfer")
				var target, request string
				if action == "transfer" {
					step, target = "start", pauseTarget(g, args[1])
				} else if g.Transfer != nil {
					target, request = g.Transfer.Peer, g.Transfer.ID
				}
				if !g.CanTransfer(step, target, request) {
					return errors.New(i18n.T("api.group_changed"))
				}
				if !confirmDevice(cmd, i18n.T("transfer.confirm."+step, apiclient.MemberLabel(g, target))) {
					return nil
				}
				view, err := cl.ChangeAdmin(g, step, target)
				if err != nil {
					return err
				}
				return printDevices(out, cl, view)
			case "invite", "replace", "approve-replacement":
				if !g.CanInvite() {
					return errors.New(i18n.T("api.group_not_admin"))
				}
				var target string
				if action != "invite" {
					target = pauseTarget(g, args[1])
					if !g.CanRemove(target) {
						return errors.New(i18n.T("group.removeTarget"))
					}
				}
				if action == "approve-replacement" {
					return runNearby(cl, g, action, target, cmd.InOrStdin(), out)
				}
				fmt.Fprintln(out, i18n.T("group.mergeWarning"))
				var invite group.Invitation
				note := i18n.T("group.invited")
				if action == "replace" {
					label := apiclient.MemberLabel(g, target)
					if !confirmDevice(cmd, i18n.T("group.confirmReplace", label)) {
						return nil
					}
					fmt.Fprintln(out)
					invite, err = cl.CreateReplacement(g, target)
					note = i18n.T("group.replacementIssued", label)
				} else {
					invite, err = cl.CreateInvitation()
				}
				if err != nil {
					return err
				}
				fmt.Fprintln(out, note)
				fmt.Fprintln(out, invite.Token)
				fmt.Fprintln(out, i18n.T("group.inviteExpiry", invite.ExpiresAt.Local().Format(time.RFC3339)))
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
			case "open-migration", "migrate", "approve-migration", "confirm-migration", "cancel-migration":
				if action == "approve-migration" && g.Migration != nil {
					target := g.Migration.Replace
					if target != "" && (len(args) != 2 || pauseTarget(g, args[1]) != target) || target == "" && len(args) != 1 {
						return errors.New(i18n.T("migration.replaceUsage"))
					}
				}
				return runMigration(cmd, cl, g, action)
			case "rebuild":
				if !g.CanRebuild() {
					return errors.New(i18n.T("group.rebuildUnavailable"))
				}
				if !confirmDevice(cmd, i18n.T("group.confirmRebuild", g.ID)) {
					return nil
				}
				view, err := cl.RebuildGroup(g)
				if err != nil {
					return err
				}
				fmt.Fprintln(out, i18n.T("group.rebuilt"))
				printGroup(out, view)
			case "leave":
				if g.CanEnd() {
					return errors.New(i18n.T("group.endAlone"))
				}
				if g.CanInvite() {
					return errors.New(i18n.T("group.leaveAdmin"))
				}
				if !g.CanLeave() {
					return errors.New(i18n.T("api.group_changed"))
				}
				if !confirmDevice(cmd, i18n.T("group.confirmLeave", g.ID)) {
					return nil
				}
				if _, err := cl.LeaveGroup(g); err != nil {
					return err
				}
				fmt.Fprintln(out, i18n.T("group.left"))
			case "remove":
				if !g.CanInvite() {
					return errors.New(i18n.T("api.group_not_admin"))
				}
				target := pauseTarget(g, args[1])
				if target == "" || !g.CanRemove(target) {
					return errors.New(i18n.T("group.removeTarget"))
				}
				if !confirmDevice(cmd, i18n.T("group.confirmRemove", apiclient.MemberLabel(g, target))) {
					return nil
				}
				view, err := cl.RemoveMember(g, target)
				if err != nil {
					return err
				}
				fmt.Fprintln(out, i18n.T("group.removed"))
				return printDevices(out, cl, view)
			case "nearby", "approve", "cancel-nearby":
				return runNearby(cl, g, action, "", cmd.InOrStdin(), out)
			case "recover":
				view, err := cl.RecoverJoin()
				if err != nil {
					return err
				}
				switch {
				case view.State == group.Removed:
					printGroup(out, view)
				case view.AckPending:
					fmt.Fprintln(out, i18n.T("group.ackPending"))
				case g.MigrationPending:
					fmt.Fprintln(out, i18n.T("migration.done"))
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
					if g.CanInvite() && len(g.Members) > 1 {
						return errors.New(i18n.T("group.leaveAdmin"))
					}
					return errors.New(i18n.T("api.group_changed"))
				}
				prompt := i18n.T("group.confirm", g.ID)
				if g.MigrationPending {
					prompt = i18n.T("migration.cancelPending")
				} else if discard {
					prompt = i18n.T("group.confirmCancelJoin")
				}
				if !confirmDevice(cmd, prompt) {
					return nil
				}
				if discard {
					view, err := cl.CancelJoin(g)
					if err != nil {
						return err
					}
					if g.MigrationPending {
						fmt.Fprintln(out, i18n.T("migration.stopped"))
						printGroup(out, view)
					} else {
						fmt.Fprintln(out, i18n.T("group.joinCancelled"))
					}
				} else {
					if _, err = cl.EndGroup(g); err != nil {
						return err
					}
					fmt.Fprintln(out, i18n.T("group.ended"))
				}
			case "join":
				if g.PendingJoin != "" {
					return errors.New(i18n.T("api.group_join_pending"))
				}
				if g.RejoinBlocked {
					return errors.New(i18n.T("api.source_conflict"))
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
				if view.State == group.Removed {
					printGroup(out, view)
				} else if view.AckPending {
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
				} else if g.CanPair() {
					fmt.Fprintln(out, "  tsdo devices nearby  "+i18n.T("near.find"))
				}
				if g.CanPair() && g.Nearby == nil {
					fmt.Fprintln(out, "  tsdo devices join    "+apiclient.JoinLabel(g))
				}
				if g.State == group.Independent && g.PendingJoin == "" && g.Nearby == nil && g.Migration == nil {
					fmt.Fprintln(out, "  tsdo devices create  "+i18n.T("group.create"))
				} else if g.CanEnd() {
					fmt.Fprintln(out, "  tsdo devices end     "+i18n.T("group.end"))
				}
			}
			return nil
		},
	}
}

func confirmDevice(cmd *cobra.Command, prompt string) bool {
	fmt.Fprint(cmd.OutOrStdout(), prompt)
	answer, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes", "是":
		return true
	}
	fmt.Fprintln(cmd.OutOrStdout(), i18n.T("group.cancelled"))
	return false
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
	for _, event := range g.Removals {
		if strings.HasPrefix(event.MemberID, arg) {
			return ""
		}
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
		if g.MigrationResidual != "" {
			fmt.Fprintln(w, i18n.T("migration.residual", g.MigrationResidual))
		} else if g.CanMigrate {
			fmt.Fprintln(w, i18n.T("migration.detached"))
		} else if g.Left && !g.RejoinBlocked {
			fmt.Fprintln(w, i18n.T("group.leftHelp"))
		} else if g.PreviousGroup && !g.Left && g.PendingJoin == "" {
			fmt.Fprintln(w, i18n.T("group.previous"))
		}
	case group.Active:
		fmt.Fprintln(w, i18n.T("group.roster", g.ID, g.Version))
		role := "group.role." + g.Role
		if i18n.T(role) == role {
			role = "group.admin"
		}
		if x := g.Transfer; x != nil {
			fmt.Fprintln(w, i18n.T("transfer."+x.Phase, apiclient.MemberLabel(g, x.Peer)))
			for _, step := range []string{"accept", "decline", "cancel"} {
				if g.CanTransfer(step, x.Peer, x.ID) {
					fmt.Fprintln(w, "  tsdo devices "+step+"-transfer   "+i18n.T("transfer."+step))
				}
			}
		} else {
			fmt.Fprintln(w, i18n.T(role, len(g.Members), shortID(g.MemberID)))
		}
	case group.Removed:
		fmt.Fprintln(w, i18n.T("group.removedState"))
		fmt.Fprintln(w, i18n.T("group.removedHelp"))
	default:
		fmt.Fprintln(w, i18n.T("cli.err.group"))
		return
	}
	if g.RejoinBlocked {
		fmt.Fprintln(w, i18n.T("api.source_conflict"))
	}
	if g.SuccessionConflict {
		fmt.Fprintln(w, i18n.T("api.group_succession_conflict"))
	} else if g.SuccessionPending {
		fmt.Fprintln(w, i18n.T("api.group_succession_pending"))
	}
	if g.PendingJoin != "" {
		if g.MigrationPending {
			fmt.Fprintln(w, i18n.T("migration.pending"))
			fmt.Fprintln(w, "  tsdo devices recover      "+i18n.T("migration.resume"))
			fmt.Fprintln(w, "  tsdo devices cancel-join  "+i18n.T("migration.cancel"))
		} else {
			fmt.Fprintln(w, i18n.T("group.pending", shortID(g.PendingJoin)))
			fmt.Fprintln(w, "  tsdo devices recover      "+i18n.T("group.recover"))
			fmt.Fprintln(w, "  tsdo devices cancel-join  "+i18n.T("group.cancelJoin"))
		}
	} else if g.AckPending {
		fmt.Fprintln(w, apiclient.AckNotice(g))
		fmt.Fprintln(w, "  tsdo devices recover      "+i18n.T("group.retryAck"))
	}
	printMigration(w, g)
	if g.CanRebuild() {
		fmt.Fprintln(w, "  tsdo devices rebuild "+i18n.T("group.rebuild"))
	}
	if g.CanLeave() {
		fmt.Fprintln(w, "  tsdo devices leave   "+i18n.T("group.leave"))
	}
	if g.State == group.Active {
		if g.CanInvite() && len(g.Members) > 1 {
			fmt.Fprintln(w, i18n.T("transfer.usage"))
			fmt.Fprintln(w, i18n.T("group.removeUsage"))
			fmt.Fprintln(w, i18n.T("group.replaceUsage"))
		}
		if g.PausedAll {
			fmt.Fprintln(w, i18n.T("group.pausedAll"))
		}
		fmt.Fprintln(w, i18n.T("group.pauseUsage"))
		fmt.Fprintln(w, i18n.T("group.pauseHelp"))
	} else if g.State == group.Independent && !g.PreviousGroup {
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
		if !g.SuccessionPending && !g.SuccessionConflict {
			if st.MembershipUnconfirmed && g.CanLeave() {
				fmt.Fprintln(w, i18n.T("group.unconfirmed"))
			} else if st.Online() == 0 && !g.SyncPaused() && !st.HasConflict() {
				fmt.Fprintln(w, i18n.T("group.waiting"))
			}
		}
	}
	if len(g.Removals) > 0 {
		fmt.Fprintln(w, i18n.T("ack.title"))
		fmt.Fprintln(w, i18n.T("ack.hint"))
		for i := len(g.Removals) - 1; i >= 0; i-- {
			title, lines := apiclient.RemovalLines(g, g.Removals[i])
			fmt.Fprintln(w, "  "+title)
			for _, line := range lines {
				fmt.Fprintln(w, "    "+line)
			}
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
