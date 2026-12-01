package notify

import (
	"crypto/tls"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ergochat/irc-go/ircevent"
	"github.com/ergochat/irc-go/ircmsg"
	"github.com/sirupsen/logrus"
)

var irc_server = os.Getenv("IRC_SERVER")
var irc_channel = os.Getenv("IRC_CHANNEL")
var irc_nick = os.Getenv("IRC_NICK")
var irc_tls = os.Getenv("IRC_TLS") != "false"
var irc_sasl_login = os.Getenv("IRC_SASL_LOGIN")
var irc_sasl_password = os.Getenv("IRC_SASL_PASSWORD")

// set once in StartIRC, nil if irc is not configured
var irc_conn *ircevent.Connection

// StartIRC connects to the configured irc server in the background, no-op if not configured
func StartIRC() {
	if !IRCConfigured() {
		return
	}

	nick := irc_nick
	if nick == "" {
		nick = "blockexchange"
	}

	conn := &ircevent.Connection{
		Server:          irc_server,
		Nick:            nick,
		User:            nick,
		RealName:        "blockexchange notifications",
		UseTLS:          irc_tls,
		TLSConfig:       &tls.Config{},
		QuitMessage:     "bye",
		AllowTruncation: true,
		Log:             log.New(logrus.StandardLogger().WriterLevel(logrus.InfoLevel), "irc: ", 0),
	}
	if irc_sasl_login != "" {
		conn.UseSASL = true
		conn.SASLLogin = irc_sasl_login
		conn.SASLPassword = irc_sasl_password
	}

	conn.AddConnectCallback(func(ircmsg.Message) {
		err := conn.Join(irc_channel)
		if err != nil {
			logrus.WithError(err).Warn("irc join failed")
		}
	})

	irc_conn = conn

	go func() {
		// initial connect, retry until it succeeds (Loop() handles reconnects afterwards)
		delay := 5 * time.Second
		for {
			err := conn.Connect()
			if err == nil {
				break
			}
			logrus.WithFields(logrus.Fields{
				"server": irc_server,
				"err":    err.Error(),
				"retry":  delay.String(),
			}).Warn("irc connect failed")
			time.Sleep(delay)
			delay = min(delay*2, 5*time.Minute)
		}
		logrus.WithFields(logrus.Fields{
			"server":  irc_server,
			"channel": irc_channel,
		}).Info("irc connected")
		conn.Loop()
	}()
}

// sanitizeIRC makes the message safe for a single irc line
func sanitizeIRC(msg string) string {
	return strings.NewReplacer("\r", " ", "\n", " ", "\x00", "").Replace(msg)
}

// IRCConnected returns true if the irc connection is configured and currently established
func IRCConnected() bool {
	return irc_conn != nil && irc_conn.Connected()
}

// IRCDigestHour returns the utc hour of the daily digest (IRC_DIGEST_HOUR, default 18)
func IRCDigestHour() int {
	h, err := strconv.Atoi(os.Getenv("IRC_DIGEST_HOUR"))
	if err != nil || h < 0 || h > 23 {
		return 18
	}
	return h
}

// set once at startup on the nodes without irc connection, forwards the lines to the worker node
var irc_forward func(lines []string) error

// IRCConfigured returns true if the irc server and channel are configured
func IRCConfigured() bool {
	return irc_server != "" && irc_channel != ""
}

// SetIRCForwarder sets the function that forwards the messages to the irc-connected node (call before serving requests)
func SetIRCForwarder(fn func(lines []string) error) {
	irc_forward = fn
}

// IRCRelayed posts the lines forwarded from another node, only on the local connection
func IRCRelayed(lines []string) {
	ircPost(lines)
}

// ircSend posts the lines on the local connection, or forwards them to the irc-connected node
func ircSend(lines ...string) {
	if irc_conn != nil {
		ircPost(lines)
		return
	}

	forward := irc_forward
	if forward == nil || !IRCConfigured() {
		return
	}
	go func() {
		err := forward(lines)
		if err != nil {
			logrus.WithError(err).Warn("irc forward failed")
		}
	}()
}

// ircPost posts the lines (in order) to the configured channel in the background, errors are only logged
func ircPost(lines []string) {
	conn := irc_conn
	if conn == nil {
		return
	}

	go func() {
		for _, line := range lines {
			err := conn.Privmsg(irc_channel, sanitizeIRC(line))
			if err != nil {
				logrus.WithFields(logrus.Fields{
					"channel": irc_channel,
					"err":     err.Error(),
				}).Warn("irc notification failed")
				return
			}
		}
	}()
}
