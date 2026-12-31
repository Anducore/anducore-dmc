//go:build linux

package inventory

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"time"

	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

const linuxLoginDSessionQueryLimit = 64

type linuxUserSession struct {
	sessionID string
	username  string
	state     string
	typeName  string
	className string
	logonMs   int64
}

type linuxSessionCollection struct {
	sessions []linuxUserSession
	partial  bool
}

func runLinuxUserSessionCommand(ctx context.Context, name string, args ...string) (string, error) {
	commandCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	output, err := exec.CommandContext(commandCtx, name, args...).Output()
	if err != nil {
		return "", err
	}
	return string(output), nil
}

func parseLinuxLoginDSessionIDs(output string, limit int) []string {
	ids := make([]string, 0)
	seen := make(map[string]struct{})
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || fields[0] == "SESSION" {
			continue
		}
		id := fields[0]
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
		if limit > 0 && len(ids) >= limit {
			break
		}
	}
	return ids
}

func linuxSessionStateFromLoginD(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "active", "online":
		return "active"
	case "closing":
		return "other"
	default:
		return "unknown"
	}
}

func linuxSessionTypeFromLoginD(sessionType, tty, seat string) string {
	normalized := strings.ToLower(strings.TrimSpace(sessionType))
	if normalized != "" && normalized != "unspecified" {
		return normalized
	}
	if strings.HasPrefix(tty, "tty") {
		return "console"
	}
	if strings.HasPrefix(tty, "pts/") {
		return "terminal"
	}
	if seat != "" && seat != "-" {
		return "console"
	}
	return "unknown"
}

func parseLinuxLoginDLogonTime(value string) int64 {
	fields := strings.Fields(value)
	for index, field := range fields {
		if len(field) != len("2006-01-02") || strings.Count(field, "-") != 2 || index+1 >= len(fields) {
			continue
		}
		if parsed, err := time.ParseInLocation("2006-01-02 15:04:05", field+" "+fields[index+1], time.Local); err == nil {
			return parsed.UnixMilli()
		}
	}
	return 0
}

func parseLinuxLoginDSessionProperties(sessionID, output string) linuxUserSession {
	properties := make(map[string]string)
	for _, line := range strings.Split(output, "\n") {
		name, value, found := strings.Cut(strings.TrimSpace(line), "=")
		if found {
			properties[name] = value
		}
	}
	return linuxUserSession{
		sessionID: sessionID,
		username:  strings.TrimSpace(properties["Name"]),
		state:     linuxSessionStateFromLoginD(properties["State"]),
		typeName:  linuxSessionTypeFromLoginD(properties["Type"], properties["TTY"], properties["Seat"]),
		className: strings.ToLower(strings.TrimSpace(properties["Class"])),
		logonMs:   parseLinuxLoginDLogonTime(properties["Timestamp"]),
	}
}

func splitLinuxLoginDSessionGroups(output string) []string {
	groups := make([]string, 0)
	for _, group := range strings.Split(strings.ReplaceAll(output, "\r\n", "\n"), "\n\n") {
		if strings.TrimSpace(group) != "" {
			groups = append(groups, group)
		}
	}
	return groups
}

func parseLinuxLoginDSessionsProperties(sessionIDs []string, output string) []linuxUserSession {
	groups := splitLinuxLoginDSessionGroups(output)
	if len(groups) != len(sessionIDs) {
		return nil
	}
	sessions := make([]linuxUserSession, 0, len(sessionIDs))
	for index, group := range groups {
		sessions = append(sessions, parseLinuxLoginDSessionProperties(sessionIDs[index], group))
	}
	return sessions
}

func queryLinuxLoginDSessions(ctx context.Context, sessionIDs []string) ([]linuxUserSession, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	args := []string{"show-session"}
	args = append(args, sessionIDs...)
	for _, property := range []string{"Name", "Type", "Class", "State", "TTY", "Seat", "Timestamp"} {
		args = append(args, "-p", property)
	}
	output, err := runLinuxUserSessionCommand(ctx, "loginctl", args...)
	if err == nil {
		if sessions := parseLinuxLoginDSessionsProperties(sessionIDs, output); sessions != nil {
			return sessions, nil
		}
	}
	sessions := make([]linuxUserSession, 0, len(sessionIDs))
	failures := 0
	for _, sessionID := range sessionIDs {
		session, queryErr := queryLinuxLoginDSession(ctx, sessionID)
		if queryErr != nil {
			failures++
			continue
		}
		sessions = append(sessions, session)
	}
	if failures == len(sessionIDs) {
		if err != nil {
			return nil, err
		}
		return nil, errors.New("não foi possível consultar sessões no systemd-logind")
	}
	return sessions, nil
}

func queryLinuxLoginDSession(ctx context.Context, sessionID string) (linuxUserSession, error) {
	output, err := runLinuxUserSessionCommand(
		ctx,
		"loginctl",
		"show-session",
		sessionID,
		"-p", "Name",
		"-p", "Type",
		"-p", "Class",
		"-p", "State",
		"-p", "TTY",
		"-p", "Seat",
		"-p", "Timestamp",
	)
	if err != nil {
		return linuxUserSession{}, err
	}
	return parseLinuxLoginDSessionProperties(sessionID, output), nil
}

func collectLinuxLoginDSessions(ctx context.Context) (linuxSessionCollection, error) {
	output, err := runLinuxUserSessionCommand(ctx, "loginctl", "list-sessions", "--no-legend")
	if err != nil {
		return linuxSessionCollection{}, err
	}
	allIDs := parseLinuxLoginDSessionIDs(output, 0)
	ids := parseLinuxLoginDSessionIDs(output, linuxLoginDSessionQueryLimit)
	collection := linuxSessionCollection{partial: len(ids) < len(allIDs)}
	sessions, queryErr := queryLinuxLoginDSessions(ctx, ids)
	if queryErr != nil {
		return linuxSessionCollection{}, queryErr
	}
	if len(sessions) < len(ids) {
		collection.partial = true
	}
	for _, session := range sessions {
		if !strings.HasPrefix(session.className, "user") || session.username == "" {
			continue
		}
		collection.sessions = append(collection.sessions, session)
	}
	return collection, nil
}

func parseLinuxWhoSessions(output string, now time.Time) []linuxUserSession {
	sessions := make([]linuxUserSession, 0)
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		username, tty := fields[0], fields[1]
		if username == "" || tty == "" {
			continue
		}
		var logonMs int64
		if parsed, err := time.ParseInLocation("2006-01-02 15:04", fields[2]+" "+fields[3], now.Location()); err == nil {
			logonMs = parsed.UnixMilli()
		}
		typeName := "terminal"
		if strings.HasPrefix(tty, "tty") {
			typeName = "console"
		}
		sessions = append(sessions, linuxUserSession{
			sessionID: tty, username: username, state: "active", typeName: typeName, className: "user", logonMs: logonMs,
		})
	}
	return sessions
}

func parseLinuxLastLoggedInUser(output string) string {
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		username := strings.TrimSpace(fields[0])
		switch username {
		case "", "reboot", "shutdown", "runlevel", "wtmp":
			continue
		default:
			return username
		}
	}
	return ""
}

func collectLinuxSessions(ctx context.Context, now time.Time) (linuxSessionCollection, error) {
	if collection, err := collectLinuxLoginDSessions(ctx); err == nil {
		return collection, nil
	}
	output, err := runLinuxUserSessionCommand(ctx, "who")
	if err != nil {
		return linuxSessionCollection{}, err
	}
	return linuxSessionCollection{sessions: parseLinuxWhoSessions(output, now)}, nil
}

func linuxLastLoggedInUser(ctx context.Context) (string, error) {
	output, err := runLinuxUserSessionCommand(ctx, "last", "-n", "20", "-w")
	if err != nil {
		return "", err
	}
	return parseLinuxLastLoggedInUser(output), nil
}

func linuxLastLoggedInUserFromSessions(sessions []linuxUserSession) string {
	best := ""
	var bestLogonMs int64 = -1
	for _, session := range sessions {
		username := strings.TrimSpace(session.username)
		if username == "" {
			continue
		}
		if bestLogonMs < 0 || session.logonMs >= bestLogonMs {
			best = username
			bestLogonMs = session.logonMs
		}
	}
	return best
}

func collectLinuxUserSessions(ctx context.Context) *agentv1.UserSessionsReport {
	now := time.Now()
	report := &agentv1.UserSessionsReport{
		TimestampMs:                  now.UnixMilli(),
		CollectionState:              "unavailable",
		SupportsDisconnectedSessions: false,
	}
	lastUser, lastErr := linuxLastLoggedInUser(ctx)
	collection, sessionsErr := collectLinuxSessions(ctx, now)
	if sessionsErr != nil {
		report.LastLoggedInUser = lastUser
		return report
	}
	// Em sistemas com systemd recente o utmp/wtmp não é mais gravado, então o
	// `last` fica vazio ou desatualizado; as sessões vivas do logind passam a
	// ser a única fonte confiável de usuário recente e prevalecem quando existem.
	if sessionUser := linuxLastLoggedInUserFromSessions(collection.sessions); sessionUser != "" {
		report.LastLoggedInUser = sessionUser
	} else {
		report.LastLoggedInUser = lastUser
	}
	for _, session := range collection.sessions {
		if strings.TrimSpace(session.username) == "" {
			continue
		}
		report.Sessions = append(report.Sessions, &agentv1.DeviceUserSession{
			Username:    session.username,
			SessionId:   session.sessionID,
			State:       session.state,
			SessionType: session.typeName,
			LogonTimeMs: session.logonMs,
		})
	}
	usedSessionUser := report.LastLoggedInUser != "" && report.LastLoggedInUser == linuxLastLoggedInUserFromSessions(collection.sessions)
	if (lastErr != nil && !usedSessionUser) || collection.partial {
		report.CollectionState = "partial"
	} else {
		report.CollectionState = "ok"
	}
	return report
}

func (c *linuxCollector) CollectUserSessions(ctx context.Context) (*agentv1.UserSessionsReport, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}
	return collectLinuxUserSessions(ctx), nil
}
