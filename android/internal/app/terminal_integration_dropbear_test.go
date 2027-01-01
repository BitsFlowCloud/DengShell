package app

import (
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"testing"

	"golang.org/x/crypto/ssh"
)

func startFakeBannerSSHServer(t *testing.T, serverVersion string) *ssh.Client {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate host key: %v", err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatalf("new signer: %v", err)
	}
	cfg := &ssh.ServerConfig{
		ServerVersion: serverVersion,
		NoClientAuth:  true,
	}
	cfg.AddHostKey(signer)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		sconn, chans, reqs, err := ssh.NewServerConn(conn, cfg)
		if err != nil {
			_ = conn.Close()
			return
		}
		defer sconn.Close()
		go ssh.DiscardRequests(reqs)
		for ch := range chans {
			_ = ch.Reject(ssh.Prohibited, "unused in banner test")
		}
	}()

	client, err := ssh.Dial("tcp", ln.Addr().String(), &ssh.ClientConfig{
		User:            "root",
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	})
	if err != nil {
		t.Fatalf("ssh.Dial(%s): %v", serverVersion, err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func TestPrepareTerminalIntegrationSkipsDropbear(t *testing.T) {
	prepared := terminalIntegration{
		command: "sh -c 'bootstrap-payload'",
		inline:  true,
	}

	dropbearClient := startFakeBannerSSHServer(t, "SSH-2.0-dropbear_2022.83")
	dropbearSession := &Session{
		client:              dropbearClient,
		preparedIntegration: &prepared,
	}
	if got := dropbearSession.prepareTerminalIntegration(); got.command != "" {
		t.Fatalf("expected Dropbear session to skip shell integration exec, got command=%q", got.command)
	}

	opensshClient := startFakeBannerSSHServer(t, "SSH-2.0-OpenSSH_9.6")
	opensshSession := &Session{
		client:              opensshClient,
		preparedIntegration: &prepared,
	}
	if got := opensshSession.prepareTerminalIntegration(); got.command != prepared.command {
		t.Fatalf("expected OpenSSH session to keep prepared integration command, got %q", got.command)
	}
}
