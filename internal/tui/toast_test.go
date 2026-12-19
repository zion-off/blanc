package tui

import "testing"

func requireNotice(t *testing.T, toast *toaster, want string) {
	t.Helper()
	if text, _ := toast.current(); text != want {
		t.Fatalf("notice = %q, want %q", text, want)
	}
}

func TestToaster_ARunningNoticeIgnoresTheTimeLimitUntilItStops(t *testing.T) {
	toast := &toaster{}
	run := toast.startRunning("Start session")
	toast.expire(toast.seq)
	requireNotice(t, toast, "Running “Start session”…")
	toast.stopRunning(run)
	requireNotice(t, toast, "")
}

func TestToaster_StartingARunReplacesTheNoticeOnScreen(t *testing.T) {
	toast := &toaster{}
	toast.show("Item deleted", false)
	toast.startRunning("Start session")
	requireNotice(t, toast, "Running “Start session”…")
}

func TestToaster_TheNewestRunningNoticeShowsWithItsLabel(t *testing.T) {
	toast := &toaster{}
	start, send := toast.startRunning("Start session"), toast.startRunning("Send the brief")
	toast.report(start, "Looking up session abc")
	requireNotice(t, toast, "Start session: Looking up session abc")
	toast.report(send, "Sending")
	requireNotice(t, toast, "Send the brief: Sending")
	toast.stopRunning(send)
	requireNotice(t, toast, "Start session: Looking up session abc")
}

func TestToaster_AReportAfterTheRunStoppedIsIgnored(t *testing.T) {
	toast := &toaster{}
	run := toast.startRunning("Start session")
	toast.stopRunning(run)
	toast.report(run, "Late")
	requireNotice(t, toast, "")
}
