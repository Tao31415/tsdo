package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"tsdo/internal/apiclient"
	"tsdo/internal/group"
	"tsdo/internal/i18n"
)

func printNearby(out io.Writer, g group.Status) {
	w := g.Nearby
	if w == nil {
		return
	}
	fmt.Fprintln(out, i18n.T("near.window", w.ID[:12], w.ExpiresAt.Local().Format("15:04:05")))
	switch {
	case w.Approved:
		fmt.Fprintln(out, i18n.T("near.approved"))
	case w.Code == "":
		fmt.Fprintln(out, i18n.T("near.wait"))
	default:
		fmt.Fprintln(out, i18n.T("near.code", w.Code))
		fmt.Fprintln(out, i18n.T("near.compare"))
		if g.CanInvite() {
			fmt.Fprintln(out, "  tsdo devices approve  "+i18n.T("near.approve"))
			if len(g.Members) > 1 {
				fmt.Fprintln(out, i18n.T("near.replaceUsage"))
			}
		} else {
			fmt.Fprintln(out, i18n.T("near.pending"))
		}
	}
	fmt.Fprintln(out, "  tsdo devices cancel-nearby  "+i18n.T("near.cancel"))
}

func runNearby(cl *apiclient.Client, g group.Status, action, target string, in io.Reader, out io.Writer) error {
	w := g.Nearby
	answer := func() string {
		line, _ := bufio.NewReader(io.LimitReader(in, 64)).ReadString('\n')
		return strings.ToLower(strings.TrimSpace(line))
	}
	cancel := func() error {
		if w == nil {
			return errors.New(i18n.T("api.nearby_closed"))
		}
		if _, err := cl.CancelNearby(*w); err != nil {
			return err
		}
		fmt.Fprintln(out, i18n.T("near.closed"))
		return nil
	}
	var err error
	switch {
	case action == "cancel-nearby":
		return cancel()
	case action == "approve" || action == "approve-replacement":
		if !g.CanInvite() {
			return errors.New(i18n.T("api.group_not_admin"))
		}
		if w == nil || w.Code == "" || w.Approved {
			return errors.New(i18n.T("api.group_join_changed"))
		}
		fmt.Fprintln(out, i18n.T("group.mergeWarning"))
		printNearby(out, g)
		if action == "approve-replacement" {
			fmt.Fprint(out, i18n.T("near.confirmReplace", apiclient.MemberLabel(g, target)))
		} else {
			fmt.Fprint(out, i18n.T("near.confirm"))
		}
		switch answer() {
		case "y", "yes", "是":
			if action == "approve-replacement" {
				g, err = cl.ApproveReplacement(*w, w.Code, target)
			} else {
				g, err = cl.ApproveNearby(*w, w.Code)
			}
		default:
			return cancel()
		}
	case w != nil:
		fmt.Fprintln(out, i18n.T("group.mergeWarning"))
	case g.CanInvite():
		fmt.Fprintln(out, i18n.T("group.mergeWarning"))
		g, err = cl.OpenNearby(g)
	case g.PendingJoin != "":
		return errors.New(i18n.T("api.group_join_pending"))
	case g.RejoinBlocked:
		return errors.New(i18n.T("api.source_conflict"))
	case !g.CanPair():
		return errors.New(i18n.T("api.group_already_grouped"))
	default:
		ids, scanErr := cl.BrowseNearby()
		if scanErr != nil {
			return scanErr
		}
		if len(ids) == 0 {
			fmt.Fprintln(out, i18n.T("near.empty"))
			return nil
		}
		fmt.Fprintln(out, i18n.T("group.mergeWarning"))
		fmt.Fprintln(out, i18n.T("near.choose"))
		for i, id := range ids {
			fmt.Fprintf(out, "  %d  %s\n", i+1, id[:12])
		}
		fmt.Fprint(out, i18n.T("near.select"))
		index, _ := strconv.Atoi(answer())
		if index < 1 || index > len(ids) {
			fmt.Fprintln(out, i18n.T("group.cancelled"))
			return nil
		}
		g, err = cl.ApplyNearby(ids[index-1])
	}
	if err != nil {
		return err
	}
	printNearby(out, g)
	return nil
}
