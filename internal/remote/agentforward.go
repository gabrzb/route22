package remote

import (
	"context"
	"errors"
	"io"
	"sync"

	"golang.org/x/crypto/ssh"
)

// localAgent connects to the local ssh-agent. Tests replace it.
var localAgent = func() (io.ReadWriteCloser, error) { return dialAgent(context.Background()) }

// serveAgent answers the agent channels the server opens for forwarded
// terminals, connecting each to the local agent for as long as it is open.
// The agent is dialed per channel, so one that restarts keeps working.
func (c *Connection) serveAgent() error {
	channels := c.ssh.HandleChannelOpen("auth-agent@openssh.com")
	if channels == nil {
		return errors.New("agent forwarding is already set up")
	}
	go func() {
		for incoming := range channels {
			go relayAgent(incoming)
		}
	}()
	return nil
}

func relayAgent(incoming ssh.NewChannel) {
	local, err := localAgent()
	if err != nil {
		_ = incoming.Reject(ssh.ConnectionFailed, "no local ssh-agent")
		return
	}
	channel, requests, err := incoming.Accept()
	if err != nil {
		_ = local.Close()
		return
	}
	go ssh.DiscardRequests(requests)
	var once sync.Once
	closeBoth := func() { once.Do(func() { _ = channel.Close(); _ = local.Close() }) }
	defer closeBoth()
	go func() {
		_, _ = io.Copy(channel, local)
		closeBoth()
	}()
	_, _ = io.Copy(local, channel)
}
