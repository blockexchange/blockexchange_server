package notify

import (
	"blockexchange/types"
	"fmt"
	"net/url"
	"os"

	"github.com/sirupsen/logrus"
)

const maxBioPreview = 500

func baseURL() string {
	return os.Getenv("BASE_URL")
}

func link(path string) *string {
	s := baseURL() + "/#" + path
	return &s
}

// sendAsync sends the notification in the background, errors are only logged
func sendAsync(nn *NtfyNotification) {
	go func() {
		err := Send(nn, true)
		if err != nil {
			logrus.WithFields(logrus.Fields{
				"title": nn.Title,
				"err":   err.Error(),
			}).Warn("ntfy notification failed")
		}
	}()
}

// UserSignup notifies about a newly registered user
func UserSignup(user *types.User) {
	sendAsync(&NtfyNotification{
		Title:    "New user signup",
		Message:  fmt.Sprintf("User '%s' registered (type: %s)", user.Name, user.Type),
		Tags:     []string{"bust_in_silhouette"},
		Click:    link("/user/" + url.PathEscape(user.Name)),
		Priority: 3,
	})
}

// SchemaCreated notifies about a newly created (completed) schematic
func SchemaCreated(schema *types.Schema, username string) {
	preview := baseURL() + "/api/schema/" + url.PathEscape(schema.UID) + "/screenshot"
	message := fmt.Sprintf("Schematic '%s' created by '%s' (%dx%dx%d)", schema.Name, username, schema.SizeX, schema.SizeY, schema.SizeZ)
	click := link("/schema/" + url.PathEscape(username) + "/" + url.PathEscape(schema.Name))

	ircSend(message + ": " + *click)

	sendAsync(&NtfyNotification{
		Title:    "New schematic",
		Message:  message,
		Tags:     []string{"building_construction"},
		Click:    click,
		Priority: 3,
		Attach:   &preview,
		Filename: schema.Name + ".png",
	})
}

// UserBioUpdated notifies about a changed user bio
func UserBioUpdated(user *types.User) {
	bio := []rune(user.Bio)
	preview := string(bio)
	if len(bio) > maxBioPreview {
		preview = string(bio[:maxBioPreview]) + "…"
	}
	if preview == "" {
		preview = "(bio cleared)"
	}

	sendAsync(&NtfyNotification{
		Title:    fmt.Sprintf("Bio updated: %s", user.Name),
		Message:  preview,
		Tags:     []string{"memo"},
		Click:    link("/user/" + url.PathEscape(user.Name)),
		Priority: 2,
	})
}

// SchemaStarred notifies about a new star on a schematic (ntfy only)
func SchemaStarred(schema *types.Schema, owner string, starredBy string) {
	sendAsync(&NtfyNotification{
		Title:    fmt.Sprintf("New star: %s", schema.Name),
		Message:  fmt.Sprintf("'%s' starred the schematic '%s' by '%s' (%d stars)", starredBy, schema.Name, owner, schema.Stars),
		Tags:     []string{"star"},
		Click:    link("/schema/" + url.PathEscape(owner) + "/" + url.PathEscape(schema.Name)),
		Priority: 2,
	})
}

func schemaLink(username, name string) string {
	return *link("/schema/" + url.PathEscape(username) + "/" + url.PathEscape(name))
}

// digestLines formats the daily digest: a header and one line per schematic
func digestLines(list []*types.SchemaSearchResponse, total int64) []string {
	plural := "s"
	if total == 1 {
		plural = ""
	}
	header := fmt.Sprintf("Daily digest: %d schematic%s updated in the last 24h", total, plural)
	if total > int64(len(list)) {
		header += fmt.Sprintf(", latest %d:", len(list))
	}

	lines := []string{header}
	for _, e := range list {
		s := e.Schema
		lines = append(lines, fmt.Sprintf("'%s' by '%s': %dx%dx%d, %d parts, %d views, %d downloads, %d stars - %s",
			s.Name, e.Username, s.SizeX, s.SizeY, s.SizeZ, s.TotalParts, s.Views, s.Downloads, s.Stars,
			schemaLink(e.Username, s.Name)))
	}
	return lines
}

// SchemaDigest posts the daily digest of updated schematics to irc
func SchemaDigest(list []*types.SchemaSearchResponse, total int64) {
	ircSend(digestLines(list, total)...)
}

// ServerStarted notifies about a server (re-)start with the running version (ntfy only)
func ServerStarted(executeJobs bool) {
	role := "web"
	if executeJobs {
		role = "worker"
	}
	host, _ := os.Hostname()

	sendAsync(&NtfyNotification{
		Title:    "Server started",
		Message:  fmt.Sprintf("Node '%s' (%s) started, version: %s", host, role, Version()),
		Tags:     []string{"rocket"},
		Click:    link("/"),
		Priority: 2,
	})
}
