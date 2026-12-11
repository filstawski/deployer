package cli

import (
	"regexp"
	"strings"
	"time"

	"github.com/filstawski/deployer/internal/domain"
	"github.com/filstawski/deployer/internal/termui"
)

// soon is how little time makes a running preview worth a look.
const soon = time.Hour

// dotFor is the dot that shows a deployment's state.
func dotFor(d domain.Deployment, now time.Time) termui.Dot {
	switch d.State {
	case domain.StateQueued, domain.StateBuilding, domain.StateStarting:
		return termui.Busy
	case domain.StateRunning:
		if d.ExpiresAt != nil && d.ExpiresAt.Sub(now) < soon {
			return termui.Ending
		}
		return termui.Running
	case domain.StateFailed:
		return termui.Failed
	case domain.StateExpired:
		return termui.Expired
	default:
		return termui.Stopped
	}
}

// life is the share of a deployment's lifetime that is left.
func life(d domain.Deployment, now time.Time) float64 {
	if d.ExpiresAt == nil || d.ReadyAt == nil {
		return 1
	}
	total := d.ExpiresAt.Sub(*d.ReadyAt)
	if total <= 0 {
		return 0
	}
	return min(max(float64(d.ExpiresAt.Sub(now))/float64(total), 0), 1)
}

// lifeRole is the color of a lifetime bar.
func lifeRole(d domain.Deployment, now time.Time) termui.Role {
	switch dotFor(d, now) {
	case termui.Running:
		return termui.Live
	case termui.Ending:
		return termui.Time
	default:
		return termui.Quiet
	}
}

// lifeMeter shows how much of a deployment's lifetime is left and when it
// ends. It is nil before the lifetime has begun.
func (a *app) lifeMeter(st termui.Style, d domain.Deployment) *termui.Meter {
	now := a.env.Now()
	if d.ExpiresAt == nil || d.State == domain.StateExpired || d.State == domain.StateDestroyed {
		return nil
	}
	return &termui.Meter{
		Value: life(d, now), Fill: lifeRole(d, now),
		Left: st.Bold(timeLeft(*d.ExpiresAt, now)), Right: st.Quiet("until " + moment(*d.ExpiresAt, now)),
	}
}

// timeLeft renders the time until t, such as "18h 4m left". Just after a
// lifetime began, it names the full one instead of one that lost a second.
func timeLeft(t, now time.Time) string {
	left := t.Sub(now)
	if left <= 0 {
		return "over"
	}
	return domain.FormatDuration(left.Round(30*time.Second)) + " left"
}

// moment renders a time for people: "14:05", "tomorrow 14:05", or
// "Sat 12 Dec 14:05".
func moment(t, now time.Time) string {
	t, now = t.Local(), now.Local()
	day := func(t time.Time) time.Time { y, m, d := t.Date(); return time.Date(y, m, d, 0, 0, 0, 0, t.Location()) }
	switch days := int(day(t).Sub(day(now)).Hours()/24 + 0.5); {
	case days == 0 && !t.Before(day(now)):
		return "today " + t.Format("15:04")
	case days == 1:
		return "tomorrow " + t.Format("15:04")
	case t.Year() != now.Year():
		return t.Format("2 Jan 2006 15:04")
	default:
		return t.Format("Mon 2 Jan 15:04")
	}
}

// ago renders a past time for people: "5m ago, today 14:05".
func ago(t, now time.Time) string { return relative(t, now) + ", " + moment(t, now) }

// emblemFor is the emblem with a deployment as its dot.
func emblemFor(d domain.Deployment, now time.Time, rows int) termui.Emblem {
	return termui.Emblem{Rows: rows, Dot: dotFor(d, now), Life: life(d, now), Drawn: 1, Pop: 1}
}

// cardEmblem is the height of the emblem in cards.
const cardEmblem = 6

// failure is an error as a card.
func failure(st termui.Style, title string, e *domain.Error) termui.Card {
	c := termui.Card{Dot: st.Dot(termui.Failed, time.Time{}), Title: st.Bold(title), Lines: []string{e.Message}}
	if e.Hint != "" {
		c.Notes = []string{hint(st, e.Hint)}
	}
	return c
}

// commandInHint finds commands in advice, such as "see your deployments with:
// deployer list" and "run deployer validate in the repository".
var commandInHint = regexp.MustCompile(`(?i:: |\b(?:run|running|see|with|then) )((?:sudo )?deployer [^;,()]+)`)

// hint renders advice as a sentence with its commands highlighted.
func hint(st termui.Style, text string) string {
	var out strings.Builder
	text = upperFirst(text)
	at := 0
	for _, m := range commandInHint.FindAllStringSubmatchIndex(text, -1) {
		from, to := m[2], m[3]
		// Words can follow the command.
		for _, word := range []string{" in ", " on ", " inside "} {
			if i := strings.Index(text[from:to], word); i >= 0 {
				to = from + i
			}
		}
		out.WriteString(st.Quiet(text[at:from]) + st.Signal(text[from:to]))
		at = to
	}
	out.WriteString(st.Quiet(text[at:]))
	return out.String()
}

// stateText says in words what a deployment's dot shows, with the time that
// matters in that state.
func stateText(d domain.Deployment, now time.Time) string {
	switch {
	case d.State == domain.StateRunning && d.ExpiresAt != nil:
		return timeLeft(*d.ExpiresAt, now)
	case (d.State == domain.StateStopped || d.State == domain.StateExpired) && d.PurgeAt != nil:
		return string(d.State) + ", kept for " + domain.FormatDuration(d.PurgeAt.Sub(now))
	default:
		return string(d.State)
	}
}
