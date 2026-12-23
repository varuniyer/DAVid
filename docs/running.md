# Running

`david hash` prompts on standard error, turns the terminal's echo off, reads a password from standard input up to the end of the first line, and gives the terminal its settings back, also when a signal ends it. At Ctrl-Z it gives the settings back before it stops, and when the shell continues it, it turns the echo off and prompts again. It prints the password's PBKDF2-HMAC-SHA-256 hash with a new salt and 600,000 iterations. It stops with an error when standard input is another type of file than a terminal, so the password stays out of every command line, file, and pipe.

```
david hash > password-hash
david -data-directory /var/lib/david -user me -password-hash password-hash
```

david serves plain HTTP on `127.0.0.1:5232`, which `-listen` changes, and checks HTTP basic authentication on every request. Put a TLS server or a tunnel in front of it.

`-listen fd/N` serves on the listening stream socket, Unix or TCP, that david inherits as file descriptor N. A parent process such as an init creates the socket, and its path and permissions decide which processes can connect. For example, Tailscale on the same machine ends TLS and forwards to a Unix socket with `tailscale serve --https=443 unix:/path`:

```
david -listen fd/3 -data-directory /var/lib/david -user me -password-hash password-hash
```

david routes each request by its path alone, including the path of a `Destination` header or of a multiget's `href`, so clients can reach it under any host name over the proxy's HTTPS. Serve david at the root of the proxy's host name, because david's answers name paths from the root.
