package ui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ananthanandanan/binnacle/internal/cache"
	"github.com/ananthanandanan/binnacle/internal/groups"
)

// helpKey is one line of the help: a key and what it does.
type helpKey struct{ key, does string }

// helpFor is the keys of each screen, in the order shown. The picker is
// not here: its list has its own ? help.
var helpFor = map[screen][]helpKey{
	screenHome: {
		{"↑ ↓  k j", "move (g G: first, last)"},
		{"← →  h l  e", "on the grid: the environment before, after (e: the next one)"},
		{"tab", "switch between the products grid and the service list"},
		{"/", "filter: show only services with this text"},
		{"enter", "open the service"},
		{"r", "read the account, services, databases, and stacks again from AWS"},
		{"esc", "clear the filter, or pick another profile"},
		{"?", "show or hide this help"},
		{"q", "quit"},
	},
	screenService: {
		{"↑ ↓  k j", "scroll (g G: top, bottom)"},
		{"v", "check secret keys: is every key it asks for there? (asks first)"},
		{"e", "see this app in every environment, one column each"},
		{"w", "watch its deploy: new tasks, health checks, old ones stopping (ECS)"},
		{"t", "see its tasks: running, starting, and why recent ones stopped (ECS)"},
		{"h", "who changed this service: its CloudTrail write actions"},
		{"[  ] enter", "move in the product's column (on the left); enter: its list"},
		{"l", "read this service's logs"},
		{"d", "compare its settings with another service"},
		{"c", "copy the commands under \"Command behind this\""},
		{"r", "read the service again from AWS"},
		{"esc", "back to where you opened it: Home, a list, Risks, or another service"},
		{"?", "show or hide this help"},
		{"q", "quit"},
	},
	screenPick: {
		{"↑ ↓  k j", "move"},
		{"tab", "show the services of the next profile"},
		{"/", "filter: show only services with this text"},
		{"enter", "compare with this service"},
		{"esc", "clear the filter, or go back"},
		{"?", "show or hide this help"},
		{"q", "quit"},
	},
	screenDiff: {
		{"↑ ↓  k j", "move between settings"},
		{"g  G", "first, last setting"},
		{"v", "check values: read the secrets and compare them (asks first)"},
		{"m", "link this setting with one of another name; m again unlinks"},
		{"h", "hide or show settings that are the same"},
		{"p", "pick another service to compare with"},
		{"c", "copy the commands that read both services"},
		{"r", "read the right side again from AWS"},
		{"esc", "back to the Service screen"},
		{"?", "show or hide this help"},
		{"q", "quit"},
	},
	screenAcross: {
		{"↑ ↓  k j", "move between settings"},
		{"← →", "show other columns, when they do not all fit"},
		{"v", "check values: read the secrets and compare them (asks first)"},
		{"h", "hide or show settings that are the same everywhere"},
		{"r", "read every profile again from AWS"},
		{"esc", "back to the Service screen"},
		{"?", "show or hide this help"},
		{"q", "quit"},
	},
	screenTasks: {
		{"↑ ↓  k j", "move between tasks"},
		{"g  G", "first, last task"},
		{"l", "read this task's logs (a stopped task: from start to stop)"},
		{"r", "read the tasks again from AWS"},
		{"esc", "back to the Service screen"},
		{"?", "show or hide this help"},
		{"q", "quit"},
	},
	screenResources: {
		{"↑ ↓  k j", "move"},
		{"g  G", "first, last row"},
		{"/", "filter: show only rows with this text"},
		{"enter", "open the service that uses it (databases, secrets)"},
		{"c", "copy the AWS CLI commands that read this list"},
		{"r", "read the list again from AWS"},
		{"esc", "clear the filter, or go back to where you opened the list"},
		{"?", "show or hide this help"},
		{"q", "quit"},
	},
	screenChanges: {
		{"↑ ↓  k j", "move; ↓ on the last row reads the next page"},
		{"g  G", "first, last row read"},
		{"n", "read the next page"},
		{"/", "filter: show only changes with this text (in the pages read)"},
		{"enter", "see the change in full (request field names only, no values)"},
		{"c", "copy the AWS CLI command that reads this list"},
		{"r", "read the newest changes again from AWS"},
		{"esc", "clear the filter, or go back"},
		{"?", "show or hide this help"},
		{"q", "quit"},
	},
	screenRisks: {
		{"tab  shift+tab", "switch between risks and cost"},
		{"↑ ↓  k j", "move between risks, or scroll the cost"},
		{"enter", "open the service a risk is about, or its list; on Cost, read cost"},
		{"$", "read cost: one ce:GetCostAndUsage call, billed $0.01 (asks first)"},
		{"y  n", "while it asks: read cost, or don't"},
		{"c", "copy the AWS CLI commands behind this tab"},
		{"r", "look for risks again"},
		{"esc", "back to where you opened it"},
		{"?", "show or hide this help"},
		{"q", "quit"},
	},
	screenGroups: {
		{"↑ ↓  k j", "move"},
		{"enter", "open the service"},
		{"esc", "back to where you opened it"},
		{"?", "show or hide this help"},
		{"q", "quit"},
	},
	screenWatch: {
		{"↑ ↓  k j", "scroll"},
		{"l", "read this service's logs"},
		{"t", "see its tasks"},
		{"c", "copy the commands under \"Command behind this\""},
		{"r", "read the deploy again now"},
		{"esc", "back to the Service screen"},
		{"?", "show or hide this help"},
		{"q", "quit"},
	},
	screenLogs: {
		{"↑ ↓  k j", "move between lines"},
		{"pgup  pgdn", "move 10 lines"},
		{"g  G", "oldest, newest line"},
		{"/", "filter: show only lines with this text"},
		{"f", fmt.Sprintf("following on or off (reads new lines every %ds)", int(pollEvery.Seconds()))},
		{"r", "show every line of the request on the picked line"},
		{"[  ]", "shorter or longer time range (15m, 1h, 24h)"},
		{"t", "same time in the next environment of this app (again: the one after)"},
		{"y", "copy the picked line"},
		{"c", "copy the aws logs tail command"},
		{"esc", "clear the request, then the filter, then go back"},
		{"?", "show or hide this help"},
		{"q", "quit"},
	},
}

// helpNotes are a few words under the keys, about how the screen works.
var helpNotes = map[screen]string{
	screenHome:      fmt.Sprintf("Answers from AWS are kept for %ds, so going back and forth is quick. r always asks AWS again.", int(cache.TTL.Seconds())),
	screenService:   fmt.Sprintf("Answers are kept for %ds; r asks AWS again. v reads secrets only after you say y, and keeps only key names and fingerprints.", int(cache.TTL.Seconds())),
	screenLogs:      "Log lines stay in memory and on screen only. They are never written to a file.",
	screenAcross:    "One column per service of this app, in every profile: the same name, or the same name without words like dev, staging, or prod. Equal values share a letter (A, B, …); a letter that differs from most is colored. Secrets show as \"secret\" until v reads them, after you say y.",
	screenResources: "Open with : then stacks, databases, or secrets. Secret names only: no value is read. \"Used by\" means a service on Home names it: a secret in its settings; a database by its address, its RDS secret, the same stack, a stack export, or the stack that made its secret. No value is read. Listing secrets calls secretsmanager:ListSecrets, which AWS bills at about $0.05 per 10,000 calls, so it asks first, once for each profile and region; the other calls are free.",
	screenChanges:   "Write actions from CloudTrail's event history (cloudtrail:LookupEvents, free), newest first, 50 a page. " + changesNote + ". In production the actions are red. ⚑ marks a secret that more than one service on Home uses. A request can hold settings and secrets, so only its field names show; the copied command prints the whole event.",
	screenRisks:     "Risks come from calls that are free: rds:DescribeDBInstances and DescribeDBClusters, cloudformation:DescribeStacks, ecr:DescribeImageScanFindings, and the services on Home. Cost comes from Cost Explorer, which bills $0.01 a call, so it is read only after you press $ and say y, and kept until you quit. It is never written anywhere. The copied aws ce command is billed too.",
	screenGroups:    "Each service goes in a product and an environment: from " + groups.FileName + " first, then AWS tags (Environment, Application, Component), then the words of its name, its ECS cluster's, then the profile's. A plain name may be guessed production when its product is in staging. If any of them says production, it is production. The badges at the top come from this.",
	screenWatch:     fmt.Sprintf("Reads the deploy again every %ds until it finishes or fails. Every call it makes is free. Health checks come from the load balancer (elasticloadbalancing:DescribeTargetHealth); without one, ECS checks the containers only.", int(watchEvery.Seconds())),
	screenTasks:     "Running tasks come first, then tasks that stopped in about the last hour (ECS forgets them after that), newest first. A stopped task shows why it stopped and each container's exit code.",
	screenPick:      "Compare with a service in any profile, for example staging with production.",
	screenDiff:      "Secrets are read only when you press v and then y. Each secret is read once, turned into fingerprints with a key that changes every run, and dropped at once: values are never shown or saved. Before that, \"other secret\" means two different secrets, which may still hold the same value. Plain text that looks secret shows only a fingerprint.",
}

// canHelp reports whether ? should open the help now. Not on the picker,
// which has its own, and not while typing a filter, where ? is text.
func (a App) canHelp() bool {
	switch a.screen {
	case screenHome:
		return !a.home.filtering
	case screenService:
		return true
	case screenLogs:
		return !a.logs.filtering
	case screenPick:
		return !a.diff.filtering
	case screenResources:
		return !a.res.filtering
	case screenChanges:
		return !a.chg.filtering
	case screenRisks:
		return !a.rk.asking
	case screenGroups:
		return true
	case screenDiff, screenAcross, screenTasks, screenWatch:
		return true
	}
	return false
}

// updateHelp opens or closes the help. While it shows, other keys do
// nothing, so a key pressed to close it does not also act on the screen.
func (a App) updateHelp(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "?":
		a.help, a.marks = !a.help, false
	case "m":
		a.marks = !a.marks
	case "esc", "q":
		if a.marks { // back to the keys
			a.marks = false
			break
		}
		a.help = false
	}
	return a, nil
}

// marksBody is the legend: what each mark and colour means, on every
// screen. m in help shows it.
func (a App) marksBody() string {
	width := max(a.width, 20) - 4 // 4 is the body padding
	type mark struct{ mark, means string }
	rows := []mark{
		{a.colored("●", colorGood), "running, healthy, or done"},
		{a.colored("◐", colorWarn), "in progress: a deploy, a rollout step, a health check"},
		{a.colored("▲", colorWarn), "needs a look: degraded, a risk, a warning"},
		{a.colored("✘", colorBad), "failed, or missing"},
		{a.colored("○", colorInfo), "paused, or not started yet"},
		{a.colored("✔", colorGood), "checked, and fine"},
		{hintStyle.Render("–"), "none, or nothing to show"},
		{a.colored("⚑", colorWarn), "a secret more than one service reads"},
		{"db?", "a database address in a secret that nothing links"},
		{hintStyle.Render("+2"), "two more of this kind, not named to save room"},
		{"NO ENV  ?", "no environment: nothing says where it runs"},
		{"◀ ▶ ≠ !", "diff: left only, right only, different, same secret"},
	}
	lines := []string{boldStyle.Render("What the marks mean"), ""}
	for _, r := range rows {
		pad := strings.Repeat(" ", max(1, 11-ansi.StringWidth(r.mark)))
		lines = append(lines, r.mark+pad+r.means)
	}
	lines = append(lines, "")
	colours := a.colored("red", colorBad) + " production, failed, or a high risk · " + a.colored("amber", colorWarn) +
		" take care · " + a.colored("green", colorGood) + " fine"
	lines = append(lines, colours, "", hintStyle.Render("m or esc back to the keys · ? close this help"))
	var b strings.Builder
	for i, l := range lines {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(ansi.Truncate(l, width, "…"))
	}
	return b.String()
}

// helpBody is the help for the current screen, below the top bar.
func (a App) helpBody() string {
	if a.marks {
		return a.marksBody()
	}
	width := max(a.width, 20) - 4 // 4 is the body padding
	keys := helpFor[a.screen]
	keyWidth := 0
	for _, k := range keys {
		keyWidth = max(keyWidth, ansi.StringWidth(k.key))
	}

	name := map[screen]string{screenHome: "Home", screenService: "the Service screen", screenLogs: "the Logs screen",
		screenPick: "the pick screen", screenDiff: "the Settings diff", screenAcross: "the every-environment view", screenTasks: "the Tasks screen", screenWatch: "Deploy watch", screenResources: "the " + a.res.kind.title() + " list", screenChanges: "Who changed what", screenRisks: "Risks and cost", screenGroups: "how services are sorted"}[a.screen]
	lines := []string{boldStyle.Render("Keys on " + name), ""}
	for _, k := range keys {
		pad := strings.Repeat(" ", keyWidth-ansi.StringWidth(k.key))
		lines = append(lines, a.colored(k.key, colorAccent)+pad+"   "+k.does)
	}
	if note := helpNotes[a.screen]; note != "" {
		lines = append(lines, "")
		for _, l := range strings.Split(ansi.Wordwrap(note, width, ""), "\n") {
			lines = append(lines, hintStyle.Render(l))
		}
	}
	lines = append(lines, "", hintStyle.Render("m what the marks mean · esc or ? close · : jump to a service, profile or region"))

	var b strings.Builder
	for i, l := range lines {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(ansi.Truncate(l, width, "…"))
	}
	return b.String()
}
