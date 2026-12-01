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
	if irc_server == "" || irc_channel == "" {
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

// ircSend posts the lines (in order) to the configured channel in the background, errors are only logged
func ircSend(lines ...string) {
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
