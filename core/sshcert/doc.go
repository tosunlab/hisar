// Package sshcert makes an ssh-key item an SSH certificate authority (docs/docs/security/ssh-agent.md#ssh-certificates): the authority's policy as the
// item's fields store it, issuing OpenSSH user and host certificates with golang.org/x/crypto/ssh, the certificates kept
// on a key item, and the TrustedUserCAKeys and @cert-authority lines servers and clients trust the authority with.
package sshcert
